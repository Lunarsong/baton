package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

var (
	guardCredentialRecheck = guard.Declare("credential_recheck", "skip the credential recheck under the lock")
	guardPrepareUnlocked   = guard.Declare("prepare_unlocked", "a write's Prepare phase (a password check or hash) runs under the write lock instead of before it")
	guardSystemOnly        = guard.Declare("system_only",
		"a SystemOnly operation is admitted like any other instead of refused, before the credential is looked at, as an unknown operation")
	guardBatchContinues = guard.Declare("batch_continues",
		"a batch stops at an item that ended 500 outcome_unknown, leaving the items after it unrun")
	guardBatchItems = guard.Declare("batch_items",
		"a batch's items run without their own idempotency keys (the batch's key, # and the index), so a retried batch applies them again")
)

// BatchItem is what a batch item's command knows of its batch (ruling
// R45): the batch's idempotency key and the item's index in it.
type BatchItem struct {
	Key   string
	Index int
}

// Execute runs operation op for the credential in cred. in is a pointer to
// the operation's input type, decoded and checked against its schema.
//
// A write runs the design's stages (1.1): 1 identify, 2 validate, 2a
// preauthorize, 3 the first idempotency lookup, 4 the lint, 5 the lock with
// now read after it and the credential rechecked, 6 the second lookup, then
// the operation's phases (7 authorize, 8 the lease, 9 the version, 10 the
// rules, 11 apply), 12 the events and the idempotency record, and 13 the
// commit and the feed's wake-up. A read identifies, validates and
// preauthorizes, then runs its handler, which reads detached from the
// caller.
//
// Every error Execute returns is a *problem.Problem: a refusal, or 500
// internal for anything else, which is counted in Stats.
func (e *Engine) Execute(ctx context.Context, op string, cred CredentialInput, in any) (*Reply, error) {
	return e.dispatch(ctx, op, cred, nil, in)
}

// ExecuteAs runs op as a given actor, skipping identification and the
// credential recheck: for system writes (the session sweep, first-start
// seeding), which go through the same pipeline as every other write (I1).
func (e *Engine) ExecuteAs(ctx context.Context, op string, actor *Actor, in any) (*Reply, error) {
	if actor == nil {
		return nil, problem.Internal("ExecuteAs needs an actor")
	}
	return e.dispatch(ctx, op, CredentialInput{}, actor, in)
}

func (e *Engine) dispatch(ctx context.Context, op string, cred CredentialInput, actor *Actor, in any) (*Reply, error) {
	return e.dispatchItem(ctx, op, cred, actor, in, nil)
}

// dispatchItem runs one operation; item is set when it runs as a batch's
// item.
func (e *Engine) dispatchItem(ctx context.Context, op string, cred CredentialInput, actor *Actor, in any, item *BatchItem) (*Reply, error) {
	spec, ok := e.reg.Spec(op)
	if !ok {
		return nil, e.internal(op, fmt.Errorf("no operation %q is declared", op))
	}
	// A SystemOnly operation has no route, tool or command; any caller but
	// a system actor gets the refusal of an operation that does not
	// exist, before its credential is looked at (slice 2b plan, ruling 3).
	if spec.SystemOnly && !actor.IsSystem() && !guardSystemOnly.Off() {
		p := problem.NotFound("The operation " + op)
		p.Fix = "No route serves it: only the server's own jobs run " + op + "."
		e.checkDeclared(spec, p)
		return nil, p
	}
	if spec.IsBatch() {
		return e.dispatchBatch(ctx, spec, cred, actor, in)
	}
	b, ok := e.reg.Binding(op)
	if !ok {
		return nil, e.internal(op, errors.New("no handler is bound"))
	}
	if reflect.TypeOf(in) != reflect.PointerTo(b.In) {
		return nil, e.internal(op, fmt.Errorf("input is %T, want *%s", in, b.In))
	}
	shape, err := e.shape(b.In)
	if err != nil {
		return nil, e.internal(op, err)
	}
	var reply *Reply
	at := &attempt{cred: cred, op: spec.Name, object: refusedObject(spec, shape, in)}
	if b.Kind == registry.KindRead {
		reply, err = e.read(ctx, spec, b, shape, cred, actor, in, at)
	} else {
		reply, err = e.write(ctx, spec, b, shape, cred, actor, in, at, item)
	}
	noteCaller(ctx, at.actor)
	if err != nil {
		e.checkDeclared(spec, err)
		e.recordRefusal(context.WithoutCancel(ctx), at, err)
		return nil, err
	}
	e.recordPassed(context.WithoutCancel(ctx), at)
	reply.Caller = at.actor
	return reply, nil
}

func (e *Engine) internal(op string, err error) *problem.Problem {
	e.recordInternal(op + ": " + err.Error())
	return problem.Internal(op + " failed inside the server.").MarkCounted()
}

// implicitCodes may answer any operation without being in its Errors: they
// report the server's state, not the request.
var implicitCodes = map[string]bool{problem.CodeBusy: true, problem.CodeOutcomeUnknown: true, problem.CodeInternal: true}

// checkDeclared sees every refusal an operation answers, a batch's items
// included. It counts an internal problem core did not count where it made
// it: one a handler built, or an internal violation beside a refusal
// (BAT-95). It counts a refusal whose code the operation does not declare;
// under test that is an internal error too, so the test fails (plan section
// 2: test builds fail any request whose handler returns an undeclared code).
func (e *Engine) checkDeclared(spec *registry.Spec, err error) {
	p := problem.As(err)
	if p == nil {
		return
	}
	if text, internal := internalText(p); internal && !p.Counted() {
		e.recordInternal(spec.Name + ": " + text)
		p.MarkCounted()
	}
	if implicitCodes[p.Code] || spec.AllowsError(p.Code) {
		return
	}
	e.Stats.add(func(st *Stats) { st.Undeclared++ })
	if testing.Testing() {
		e.recordInternal(fmt.Sprintf("%s returned %s, which its Errors does not declare", spec.Name, p.Code))
	}
}

func (e *Engine) write(ctx context.Context, spec *registry.Spec, b *registry.Binding, shape *registry.Shape,
	cred CredentialInput, given *Actor, in any, at *attempt, item *BatchItem) (*Reply, error) {
	var reply *Reply
	key := shape.KeyValue(in)
	err := e.runWrite(ctx, spec.Name, func() bool { return key != "" }, func(ctx context.Context, afresh func() context.Context) error {
		// Stage 1: identify and admit the credential's kind, outside the
		// lock, on the reader pool.
		a, err := e.identify(ctx, spec, shape, cred, given, in, at)
		at.actor = a
		if err != nil {
			return err
		}
		// Stage 2: validate.
		if err := e.validate(spec, shape, a, in); err != nil {
			return err
		}
		// Stage 2a: preauthorize: scope, membership and capability; a
		// workspace outside the caller's scope is the 404 of an unknown
		// key.
		sc, err := e.preauthorize(ctx, e.st.R, spec, shape, a, in, at)
		if err != nil {
			return err
		}
		ws, wsKey := sc.ws, sc.key
		at.ws, at.key = ws, key
		// Stage 3: a committed retry replays before the lint, so a newer
		// rule cannot refuse it.
		var target, hash string
		if key != "" {
			// A batch item's key is the one core derived for it (ruling
			// R45); every other key is the caller's, which never holds "#".
			if !KeyPattern.MatchString(key) && (item == nil || key != ItemKey(item.Key, item.Index)) {
				return problem.Validation("idempotency_key", "An idempotency_key matches ^[A-Za-z0-9._:-]{1,128}$.")
			}
			if a.ID == "" {
				return problem.Validation("idempotency_key", "An idempotency_key needs an identified caller.")
			}
			path := shape.PathParams(in)
			target = string(canon.MustMarshal(path))
			if hash, err = requestHash(spec.Name, path, shape.BodyValue(in)); err != nil {
				return problem.Validation("body", "The body cannot be hashed: "+err.Error())
			}
			if !guardIdemLookup.Off() {
				r, err := lookupIdem(ctx, e.st.R, ws, a.ID, key, e.cfg.Clock.NowMs())
				if err != nil {
					return err
				}
				if r != nil {
					reply, err = replay(r, spec, target, hash)
					return err
				}
			}
		}
		// Stage 4: the lint, pure, outside the lock.
		if err := e.lintStage(ctx, at, in, ws); err != nil {
			return err
		}
		// The handler's Prepare phase, outside the lock on the reader
		// pool: slow work such as a password check never holds the write
		// lock (an anonymous sign-in would otherwise hold it).
		runner := b.Handler.(writeRunner)
		pre := &Pre{Ctx: ctx, Spec: spec, Actor: a, Cred: cred, Q: e.st.R, Now: e.cfg.Clock.NowMs(), WS: ws, at: at}
		var prepared any
		if !guardPrepareUnlocked.Off() {
			e.hook(e.hooks().BeforePrepare, spec.Name)
			pre.afresh = func() {
				ctx = afresh()
				pre.Ctx, pre.Now = ctx, e.cfg.Clock.NowMs()
			}
			v, _, err := runner.prepare(pre, in)
			if err != nil {
				return err
			}
			prepared = v
			// A prepared value that holds something until its command ends
			// (an upload's share of its bytes' gate) is released once the
			// command has committed or failed, whether or not Apply ran.
			if r, ok := v.(interface{ Release() }); ok {
				defer r.Release()
			}
		}
		// Stage 5: the lock; now is read after it; the credential is
		// rechecked under it.
		var wss []int64
		if ws > 0 {
			wss = []int64{ws}
		}
		w, err := e.begin(ctx, spec.Name, ws == 0, wss...)
		if err != nil {
			return err
		}
		defer w.rollback()
		c := &Cmd{Ctx: commandContext(withClock(ctx, e.cfg.Clock)), Spec: spec, Actor: a, Now: w.now, Tx: w.tx, Q: w.tx, WS: ws, WSKey: wsKey, Key: key, Cred: cred,
			Prepared: prepared, Batch: item, e: e, w: w, scope: sc, at: at}
		if guardPrepareUnlocked.Off() {
			// Guard prepare_unlocked off: Prepare runs under the lock.
			pre.Q, pre.Now = w.tx, w.now
			e.hook(e.hooks().BeforePrepare, spec.Name)
			if c.Prepared, _, err = runner.prepare(pre, in); err != nil {
				return err
			}
			if r, ok := c.Prepared.(interface{ Release() }); ok {
				defer r.Release()
			}
		}
		if err := e.recheck(c); err != nil {
			return err
		}
		if err := e.recheckMember(c); err != nil {
			return err
		}
		if err := e.relint(c); err != nil {
			return err
		}
		e.hook(e.hooks().AfterRecheck, spec.Name)
		// Stage 6: an in-flight duplicate that waited for the lock replays.
		if key != "" && !guardIdemLookup.Off() && !guardIdemRecheck.Off() {
			r, err := lookupIdem(ctx, w.tx, ws, a.ID, key, w.now)
			if err != nil {
				return err
			}
			if r != nil {
				reply, err = replay(r, spec, target, hash)
				return err
			}
		}
		// Stages 7 to 11: the operation's phases, in order.
		out, err := runner.run(c, in)
		if err != nil {
			return err
		}
		body, err := canon.Marshal(registry.OutputBody(out))
		if err != nil {
			return fmt.Errorf("%s: response: %w", spec.Name, err)
		}
		status := spec.SuccessStatus()
		// Stage 12: the events are appended; the key is stored with the
		// response, less any secret it showed once, in the same
		// transaction.
		if key != "" {
			stored, err := withhold(body, registry.SecretPaths(b.Out))
			if err != nil {
				return err
			}
			if err := w.putIdem(ws, a.ID, key, spec.Name, target, hash, status, stored, c.keyed); err != nil {
				return err
			}
		}
		// Stage 13: commit, then wake the feed.
		if err := w.commit(); err != nil {
			return err
		}
		reply = &Reply{Status: status, Body: body, Value: out}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// After the commit, outside the transaction and the lock: the
	// operation's After reads what it adds to a fresh response (R173), and
	// the body is encoded again with it. It names no workspace. It never
	// fails the committed command: an After adds only values it has
	// already encoded (session.start's digest), and should the encoding
	// still fail, the body stays the one the command committed.
	if r := b.Handler.(writeRunner); reply.Value != nil && r.hasAfter() {
		r.after(ctx, &ReadCmd{Spec: spec, Actor: at.actor, WS: -1, Now: e.cfg.Clock.NowMs(), Cred: cred, e: e}, in, reply.Value)
		if body, err := canon.Marshal(registry.OutputBody(reply.Value)); err == nil {
			reply.Body = body
		}
	}
	return reply, nil
}

// Anonymous is the actor of a call that carries no credential (auth.login).
func Anonymous() *Actor { return &Actor{Cred: CredNone} }

// recheck is stage 5's credential recheck under the lock: a credential
// revoked, a session ended or a role lost while the command waited is
// refused, and the command changes nothing.
func (e *Engine) recheck(c *Cmd) error {
	if e.id == nil || c.Actor.IsSystem() || c.Actor.Cred == CredNone || guardCredentialRecheck.Off() {
		return nil
	}
	return e.id.Recheck(c.Ctx, c)
}

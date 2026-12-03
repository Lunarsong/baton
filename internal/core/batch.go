package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"baton/internal/problem"
	"baton/internal/registry"
)

// dispatchBatch serves a batch operation (Spec.Batch; slice 2b plan, ruling
// 2; ruling R45). It identifies and admits the caller once, so a cookie's
// CSRF token is checked once; validates the request; checks the scope and
// access the batch declares; and requires the batch's key. A request
// refused as a whole gets its own status. Then it runs each item through
// the item operation as its own command, in order, with the same
// credential and the identified actor, and with its own idempotency key,
// the batch's key plus "#" and the item's index, so a retried batch replays
// the items already applied and never applies them twice. A refused item,
// an outcome_unknown included, never stops the items after it. It answers
// 200 with a result per item.
func (e *Engine) dispatchBatch(ctx context.Context, spec *registry.Spec, cred CredentialInput, given *Actor, in any) (*Reply, error) {
	at := &attempt{cred: cred, op: spec.Name}
	reply, err := e.batch(ctx, spec, cred, given, in, at)
	if err != nil {
		e.checkDeclared(spec, err)
		e.recordRefusal(context.WithoutCancel(ctx), at, err)
		return nil, err
	}
	e.recordPassed(context.WithoutCancel(ctx), at)
	return reply, nil
}

func (e *Engine) batch(ctx context.Context, spec *registry.Spec, cred CredentialInput, given *Actor, in any, at *attempt) (*Reply, error) {
	inType := reflect.TypeOf(spec.In)
	if reflect.TypeOf(in) != reflect.PointerTo(inType) {
		return nil, e.internal(spec.Name, fmt.Errorf("input is %T, want *%s", in, inType))
	}
	shape, err := e.shape(inType)
	if err != nil {
		return nil, e.internal(spec.Name, err)
	}
	bi, ok := in.(registry.BatchInput)
	if !ok {
		return nil, e.internal(spec.Name, fmt.Errorf("%s does not implement registry.BatchInput", inType))
	}
	itemSpec, ok := e.reg.Spec(spec.Batch)
	if !ok {
		return nil, e.internal(spec.Name, fmt.Errorf("its item operation %q is not declared", spec.Batch))
	}
	ib, ok := e.reg.Binding(itemSpec.Name)
	if !ok {
		return nil, e.internal(spec.Name, fmt.Errorf("its item operation %q has no handler", itemSpec.Name))
	}
	itemShape, err := e.shape(ib.In)
	if err != nil {
		return nil, e.internal(spec.Name, err)
	}

	// Stages 1, 2 and 2a once, for the request as a whole.
	a, err := e.identify(ctx, spec, shape, cred, given, in, at)
	at.actor = a
	noteCaller(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := e.validate(spec, shape, a, in); err != nil {
		return nil, err
	}
	if _, err := e.preauthorize(ctx, e.st.R, spec, shape, a, in, at); err != nil {
		return nil, err
	}
	key := shape.KeyValue(in)
	if !BatchKeyPattern.MatchString(key) {
		return nil, problem.Validation("idempotency_key",
			"A batch needs an idempotency_key matching ^[A-Za-z0-9._:-]{1,125}$: each item's own is it, # and the item's index.")
	}
	items := bi.BatchItems()
	if max := spec.Items(); len(items) == 0 || len(items) > max {
		return nil, problem.Validation("body", fmt.Sprintf("A batch holds 1 to %d items; this one holds %d.", max, len(items)))
	}
	// The last item's key, the batch's plus "#" and its index, is a key's length at most.
	if len(ItemKey(key, len(items)-1)) > 128 {
		return nil, problem.Validation("idempotency_key",
			fmt.Sprintf("A batch of %d items needs an idempotency_key of at most %d characters, so each item's own, it, # and the index, stays within 128.", len(items), 128-len(ItemKey("", len(items)-1))))
	}

	out := registry.BatchReply{Results: make([]registry.BatchResult, 0, len(items))}
	for i, it := range items {
		res := registry.BatchResult{Index: i, Key: it.Key}
		if reflect.TypeOf(it.In) != reflect.PointerTo(ib.In) {
			return nil, e.internal(spec.Name, fmt.Errorf("item %d is %T, want *%s", i, it.In, ib.In))
		}
		item := &BatchItem{Key: key, Index: i}
		if !guardBatchItems.Off() {
			if !itemShape.SetKey(it.In, ItemKey(key, i)) {
				return nil, e.internal(spec.Name, fmt.Errorf("item %d: %s takes no idempotency_key", i, ib.In))
			}
		}
		// Each item runs as the identified actor, a copy, since the
		// recheck under each item's lock refreshes its roles and scopes.
		actor := *a
		rep, err := e.dispatchItem(ctx, itemSpec.Name, cred, &actor, it.In, item)
		if err != nil {
			p := problem.As(err)
			if p == nil {
				p = problem.Internal(itemSpec.Name + " failed inside the server.")
			}
			res.Status, res.Problem = p.Status, p
		} else {
			res.Status, res.Ack = rep.Status, json.RawMessage(rep.Body)
		}
		out.Results = append(out.Results, res)
		if res.Problem != nil && res.Problem.Code == problem.CodeOutcomeUnknown && guardBatchContinues.Off() {
			break
		}
	}
	body, err := marshalBatch(out)
	if err != nil {
		return nil, e.internal(spec.Name, err)
	}
	return &Reply{Status: spec.SuccessStatus(), Body: body, Caller: a}, nil
}

// marshalBatch encodes a batch's reply: each item's acknowledgement as its
// operation answered it, and each problem in its fixed member order.
func marshalBatch(r registry.BatchReply) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return nil, fmt.Errorf("batch reply: %w", err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

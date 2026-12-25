package attach_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/blobstore"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/tools/fakes3"
)

// TestUploadRates (guard upload_rates): an actor's uploads past its rate
// in a minute are refused with 429 rate_limited, and pass a minute later.
func TestUploadRates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		defer attach.SetRates(100, 1000)()
		w := newWorld(t, eng)
		pa7 := w.ticket()
		w.uploaded(w.impl, pa7, "a.log", []byte(strings.Repeat("a", 60)+"\n"))
		p := w.upload(w.impl, pa7, "b.log", []byte(strings.Repeat("b", 60)+"\n"), nil).
			WantProblem(t, http.StatusTooManyRequests, problem.CodeRateLimited)
		if p.RetryAfterMs <= 0 {
			t.Errorf("%+v", p)
		}
		w.Advance(61 * time.Second)
		w.uploaded(w.impl, pa7, "b.log", []byte(strings.Repeat("b", 60)+"\n"))
	})
}

// TestAttachRulesMoved (guard attach_rules_moved): a rule added while an
// upload is checked outside the lock refuses its command with a retryable
// 409 lint_rules_changed, and the retry is checked under the new rules.
func TestAttachRulesMoved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		var w *world
		once := false
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op == "attachment.upload" && !once {
				once = true
				w.lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "codename", "kind": "literal", "pattern": "bluebird",
					"reason": "The codename stays out of tickets."}).WantStatus(t, http.StatusCreated)
			}
		}}
		w = newWorld(t, eng, apitest.WithHooks(hooks))
		pa7 := w.ticket()
		data := []byte("release notes for bluebird\n")
		res := w.upload(w.impl, pa7, "notes.txt", data, nil)
		var p problem.Problem
		res.JSON(t, &p)
		if res.Status != http.StatusConflict || p.Code != problem.CodeLintRulesChanged || !p.Retryable {
			t.Errorf("%d %s", res.Status, res.Body)
		}
		w.upload(w.impl, pa7, "notes.txt", data, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		if n := w.count("SELECT COUNT(*) FROM attachment"); n != 0 {
			t.Errorf("%d attachments", n)
		}
	})
}

// TestAttachmentRefs (guard attachment_ref): a decision's picture naming
// an unknown, withdrawn or redacted attachment is refused with
// invalid_reference naming its place, and one naming a live attachment is
// recorded in attachment_ref, which the attachment's reads then show.
func TestAttachmentRefs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		raise := func(id string) *apitest.Response {
			return w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, raiseWithPicture(w.key("d"), pa7, id))
		}
		p := raise("at_01JBAAAAAAAAAAAAAAAAAAAAAA").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "options[0].images[0].image" || !strings.HasPrefix(p.Detail, "Picture 1 of option ") {
			t.Errorf("%+v", p)
		}
		gone := w.uploaded(w.impl, pa7, "gone.png", pngBytes(t, 16, 16))
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": gone.Attachment.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		raise(gone.Attachment.ID).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		live := w.uploaded(w.impl, pa7, "live.png", pngBytes(t, 24, 16))
		raise(live.Attachment.ID).WantSuccess(t)
		if n := w.count("SELECT COUNT(*) FROM attachment_ref WHERE attachment_id = ?", live.Attachment.ID); n != 1 {
			t.Errorf("%d attachment_ref rows", n)
		}
		var got api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": live.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Attachment.CitedCount != 1 || got.Attachment.Cited[0].Object != "decision" || got.Attachment.Cited[0].Place != "options[0].images[0]" {
			t.Errorf("cited %+v", got.Attachment.Cited)
		}
		var list api.AttachmentListOut
		w.impl.Call("attachment.list", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		for _, r := range list.Attachments {
			if r.ID == live.Attachment.ID && (r.Used != 1 || r.UsedIn == "" || r.Withdrawable) {
				t.Errorf("a cited row %+v", r)
			}
		}
		w.RunJob(t, attach.JobBlobs)
		w.Check(t)
	})
}

// TestRedactedRefKeptThroughEdit (guard attachment_ref_kept): a note
// that cites a picture redacted since can still be edited, keeping the
// reference, which a read then shows redacted; naming that picture in
// another place is still refused (review round 1, N4).
func TestRedactedRefKeptThroughEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		pic := w.uploaded(w.impl, pa7, "shot.png", pngBytes(t, 16, 16))
		ref := "![The shot](attachment:" + pic.Attachment.ID + ")"
		var s api.SummaryGetOut
		w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.lead.Call("summary.update", apitest.P{"key": pa7}, body{"idempotency_key": w.key("s"), "expected_version": s.Summary.Version,
			"notes": "Seen here: " + ref}).WantStatus(t, http.StatusOK)
		target := []any{body{"object": "attachment", "id": pic.Attachment.ID, "field": "content"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": w.key("r")}).WantStatus(t, http.StatusCreated)
		w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.lead.Call("summary.update", apitest.P{"key": pa7}, body{"idempotency_key": w.key("s"), "expected_version": s.Summary.Version,
			"notes": "Seen here, on Monday: " + ref}).WantStatus(t, http.StatusOK)
		w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		if !strings.Contains(s.Summary.Notes, ref) {
			t.Errorf("the notes read %q", s.Summary.Notes)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment_ref WHERE attachment_id = ?", pic.Attachment.ID); n != 1 {
			t.Errorf("%d attachment_ref rows for the redacted picture; want its one place", n)
		}
		p := w.lead.Call("summary.update", apitest.P{"key": pa7}, body{"idempotency_key": w.key("s"), "expected_version": s.Summary.Version,
			"goal": "As in " + ref}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, "redacted") {
			t.Errorf("a new place naming the redacted picture: %q", p.Detail)
		}
		w.Check(t)
	})
}

// TestGateKeepsBytes (guard blob_gate): while an upload shares its bytes'
// gate, a job cannot take it alone; once the upload leaves, it can.
func TestGateKeepsBytes(t *testing.T) {
	leave := attach.ShareGate(7, "abc")
	if attach.GateHeld(7, "abc", 50*time.Millisecond) {
		t.Error("a job took the gate while an upload shared it")
	}
	leave()
	if !attach.GateHeld(7, "abc", 50*time.Millisecond) {
		t.Error("a job could not take the gate once the upload left")
	}
}

// TestBlobPresentCheck (guard blob_present): the server's own check, run
// while nothing writes, fails when a live blob's bytes are missing from the
// store, and when a withdrawn one's are in it, however lately written.
func TestBlobPresentCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		a := w.uploaded(w.impl, pa7, "a.log", []byte("a log\n"))
		var sha string
		w.Store().R.QueryRowContext(context.Background(), "SELECT blob_sha256 FROM attachment WHERE id = ?", a.Attachment.ID).Scan(&sha)
		if err := attach.Store().Delete(context.Background(), blobstore.Key(w.WS(apitest.PA), sha)); err != nil {
			t.Fatal(err)
		}
		failed := func() (failed bool) {
			for _, c := range w.App.Checks() {
				if strings.Contains(c.Name, "blob_present") {
					failed = c.Run(context.Background(), w.Store().R) != nil
				}
			}
			return failed
		}
		if !failed() {
			t.Error("the check passed with a live blob's bytes missing")
		}
		w.withdraw(pa7, a)
		w.RunJob(t, attach.JobBlobs)
		if failed() {
			t.Error("the check failed once the attachment was withdrawn")
		}
		if err := os.WriteFile(filepath.Join(w.DataDir(), "blobs", filepath.FromSlash(blobstore.Key(w.WS(apitest.PA), sha))), []byte("a log\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if !failed() {
			t.Error("the check passed with a withdrawn file stored, written just now, while nothing writes")
		}
	})
}

// TestScanAttachments (guard scan_attachments): a rule added after a log, a
// zip's member and a picture's text chunk were stored finds each through
// the scanner, by attachment, line, member or metadata field, never the
// text, across calls continued with next.
func TestScanAttachments(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		w.uploaded(w.impl, pa7, "build.log", []byte("line one\nbuild-17 is down\n"))
		w.uploaded(w.impl, pa7, "logs.zip", zipOf(t, "logs/run-3.txt", []byte("ok\nok\nbuild-17 again\n")))
		w.uploaded(w.impl, pa7, "shot.png", pngBytes(t, 8, 8, pngChunk("tEXt", []byte("Comment\x00taken on build-17"))))
		w.lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "build-host", "kind": "literal", "pattern": "build-17",
			"confidential": true, "reason": "Build hosts stay out of tickets."}).WantStatus(t, http.StatusCreated)
		ctx := context.Background()
		rules, err := lint.ForWorkspace(ctx, w.Store().R, w.WS(apitest.PA))
		if err != nil {
			t.Fatal(err)
		}
		var all []api.LintScanHit
		next := ""
		for i := 0; i < 5; i++ {
			hits, n, err := attach.NewScanner().Scan(ctx, w.Store().R, w.WS(apitest.PA), rules, next, 2)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, hits...)
			if n == "" {
				break
			}
			next = n
		}
		var got []string
		for _, h := range all {
			if h.Rule != "build-host" || h.Ticket != pa7 || h.ID == "" {
				t.Errorf("hit %+v", h)
			}
			switch {
			case h.Member != "":
				got = append(got, "member "+h.Member)
			case h.Metadata != "":
				got = append(got, "metadata "+h.Metadata)
			default:
				got = append(got, "line "+string(rune('0'+h.Line)))
			}
		}
		want := []string{"line 2", "member logs/run-3.txt", "metadata PNG tEXt Comment"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("hits %v, want %v", got, want)
		}
	})
}

// s3World is a world whose store is the fake S3, reached through the
// outbound client with the loopback range listed.
func s3World(t *testing.T, eng store.Engine, opts ...apitest.Option) (*world, *fakes3.Server) {
	t.Helper()
	fake := fakes3.New("AKIDEXAMPLE0000000002", "fake-secret-for-the-attach-tests-0002", "", "baton")
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	t.Setenv("TEST_ATTACH_S3_ACCESS", "AKIDEXAMPLE0000000002")
	t.Setenv("TEST_ATTACH_S3_SECRET", "fake-secret-for-the-attach-tests-0002")
	opts = append(opts, apitest.WithConfig(func(c *config.Config) {
		c.Storage = config.Storage{Kind: config.StorageS3, Endpoint: srv.URL, Bucket: "baton", PathStyle: true,
			AccessKeyEnv: "TEST_ATTACH_S3_ACCESS", SecretKeyEnv: "TEST_ATTACH_S3_SECRET"}
		c.OutboundAllow = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	}))
	return newWorld(t, eng, opts...), fake
}

// TestS3Store: uploads, reads, thumbnails, a withdrawal and its job run
// against the S3-compatible store as against the disk: the bytes are in
// the bucket, never in the data directory past their checking.
func TestS3Store(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w, fake := s3World(t, eng)
		pa7 := w.ticket()
		pic := pngBytes(t, 900, 300)
		a := w.uploaded(w.impl, pa7, "shot.png", pic)
		w.RunJob(t, attach.JobBlobs)
		key := blobstore.Key(w.WS(apitest.PA), sum(pic))
		if _, ok := fake.Object("baton", key); !ok {
			t.Fatalf("the bucket holds %v", fake.Keys("baton"))
		}
		if len(fake.Keys("baton")) != 3 {
			t.Errorf("the bucket holds %v, want the picture and two thumbnails", fake.Keys("baton"))
		}
		c := w.lead.Call("attachment.content", apitest.P{"key": pa7, "id": a.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		if string(c.Body) != string(pic) {
			t.Error("the content differs")
		}
		w.lead.Call("attachment.thumbnail", apitest.P{"key": pa7, "id": a.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
		if f := w.files(); len(f) != 0 {
			t.Errorf("the data directory holds %v", f)
		}
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": a.Attachment.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		w.RunJob(t, attach.JobBlobs)
		if k := fake.Keys("baton"); len(k) != 0 {
			t.Errorf("the bucket holds %v after the withdrawal's job", k)
		}
		w.Check(t)
	})
}

// TestStoreDown (guard store_ready): with the S3 store not answering, an
// upload is refused with a retryable 503 storage_unavailable, nothing is
// recorded, and /readyz answers 503 naming the store, never its address;
// once it answers, /readyz answers ready and uploads pass.
func TestStoreDown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w, fake := s3World(t, eng)
		pa7 := w.ticket()
		// /readyz answers as the upload's refusal says it will.
		readyz := func() (int, string) {
			t.Helper()
			res, err := http.Get(w.URL + "/readyz")
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.StatusCode, string(b)
		}
		fake.Down(true)
		p := w.upload(w.impl, pa7, "a.log", []byte("a\n"), nil).WantProblem(t, http.StatusServiceUnavailable, problem.CodeStorageUnavailable)
		if err := attach.Ready(context.Background()); err == nil {
			t.Error("ready with the store down")
		}
		if code, text := readyz(); code != http.StatusServiceUnavailable || !strings.Contains(text, "attachment store") || strings.Contains(text, "http") {
			t.Errorf("/readyz with the store down: %d %q, after the upload's refusal %q", code, text, p.Fix)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment"); n != 0 {
			t.Errorf("%d attachments", n)
		}
		fake.Down(false)
		if err := attach.Ready(context.Background()); err != nil {
			t.Errorf("not ready once the store answers: %v", err)
		}
		if code, text := readyz(); code != http.StatusOK {
			t.Errorf("/readyz once the store answers: %d %q", code, text)
		}
		w.uploaded(w.impl, pa7, "a.log", []byte("a\n"))
	})
}

// commandProbe is a system operation whose command reads the S3 store, as
// a command must never: the outbound client refuses it there. It has no
// route; the test runs it through core.
type commandProbeIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body struct {
		Key string `json:"key" lint:"identifier"`
	}
}

type commandProbeOut struct {
	Refused bool   `json:"refused"`
	Err     string `json:"err"`
}

func commandProbe() deps.Module {
	return deps.Module{Name: "test.command_probe", Bind: func(r *registry.Registry, _ deps.Deps) {
		r.Declare(registry.Spec{Name: "test.command_probe", SystemOnly: true, Summary: "Read the blob store inside a command",
			Access: registry.System, Scope: registry.NoScope, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
			In: commandProbeIn{}, Out: commandProbeOut{}, Events: []string{"test.probed"}, Errors: []string{problem.CodeNotFound}})
		core.BindWrite(r, "test.command_probe", core.Write[commandProbeIn, struct{}, commandProbeOut]{
			Apply: func(c *core.Cmd, in *commandProbeIn, _ *struct{}) (*commandProbeOut, error) {
				rc, _, err := attach.Store().Open(c.Ctx, in.Body.Key)
				if err == nil {
					rc.Close()
					return &commandProbeOut{}, nil
				}
				return &commandProbeOut{Refused: strings.Contains(err.Error(), "inside a command"), Err: err.Error()}, nil
			}})
	}}
}

// TestOutboundOutsideCommand (guard outbound_outside_tx): a call to the S3
// store made inside a command is refused by the outbound client, and the
// store is never reached.
func TestOutboundOutsideCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w, fake := s3World(t, eng, apitest.WithModule(commandProbe()))
		in := &commandProbeIn{WS: apitest.PA}
		in.Body.Key = "2/" + strings.Repeat("ab", 32)
		r, err := w.App.Deps.Core.ExecuteAs(context.Background(), "test.command_probe", core.System(""), in)
		if err != nil {
			t.Fatal(err)
		}
		out := r.Value.(*commandProbeOut)
		if !out.Refused || fake.Calls()["GET"] != 0 {
			t.Errorf("inside a command: %+v; the store saw %v", out, fake.Calls())
		}
	})
}

// TestGateReleasedWithoutInsert: an upload whose command ends without
// inserting its row, here an in-flight duplicate that replays the first
// upload's answer under the lock, leaves its bytes' gate at once, so a job
// that deletes bytes never waits out the upload's lease.
func TestGateReleasedWithoutInsert(t *testing.T) {
	var calls atomic.Int32
	both, firstDone := make(chan struct{}), make(chan struct{})
	hooks := &core.Hooks{BeforeLock: func(op string) {
		if op != "attachment.upload" {
			return
		}
		switch calls.Add(1) {
		case 1:
			<-both
		case 2:
			close(both)
			<-firstDone
		}
	}}
	w := newWorld(t, store.SQLite, apitest.WithHooks(hooks))
	pa7 := w.ticket()
	data := []byte("the same log, sent twice\n")
	form := apitest.UploadForm{IdempotencyKey: "test:twice"}
	first := make(chan *apitest.Response, 1)
	go func() {
		first <- w.impl.Upload(pa7, "twice.log", data, form)
		close(firstDone)
	}()
	for calls.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	second := w.impl.Upload(pa7, "twice.log", data, form)
	(<-first).WantStatus(t, http.StatusCreated)
	second.WantSuccess(t)
	sum := sha256.Sum256(data)
	if !attach.GateHeld(w.WS(apitest.PA), hex.EncodeToString(sum[:]), 2*time.Second) {
		t.Error("the replayed upload still shares its bytes' gate after its command ended")
	}
}

// TestRefusedUploadDeletesItsBytes (guard promoted_unneeded): an upload
// refused under the lock after it promoted bytes that only a withdrawn
// attachment had left queues their delete, so the job removes them again;
// the same refusal of bytes a live attachment holds deletes nothing.
func TestRefusedUploadDeletesItsBytes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		var w *world
		var armed atomic.Bool
		rules := 0
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op == "attachment.upload" && armed.CompareAndSwap(true, false) {
				rules++
				w.lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "codename-" + string(rune('a'+rules)), "kind": "literal",
					"pattern": "bluebird-" + string(rune('a'+rules)), "reason": "The codename stays out of tickets."}).WantStatus(t, http.StatusCreated)
			}
		}}
		w = newWorld(t, eng, apitest.WithHooks(hooks))
		pa7 := w.ticket()
		stored := func(data []byte) bool {
			t.Helper()
			sum := sha256.Sum256(data)
			rc, _, err := attach.Store().Open(context.Background(), blobstore.Key(w.WS(apitest.PA), hex.EncodeToString(sum[:])))
			if errors.Is(err, blobstore.ErrNotFound) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			rc.Close()
			return true
		}
		refused := func(name string, data []byte) {
			t.Helper()
			armed.Store(true)
			res := w.upload(w.impl, pa7, name, data, nil)
			var p problem.Problem
			res.JSON(t, &p)
			if res.Status != http.StatusConflict || p.Code != problem.CodeLintRulesChanged {
				t.Fatalf("%d %s", res.Status, res.Body)
			}
			w.RunJob(t, attach.JobBlobs)
		}

		gone := pngBytes(t, 16, 16)
		a := w.uploaded(w.impl, pa7, "gone.png", gone)
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": a.Attachment.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		w.RunJob(t, attach.JobBlobs)
		if stored(gone) {
			t.Fatal("a withdrawn attachment's bytes are stored after its delete job")
		}
		refused("gone.png", gone)
		if stored(gone) {
			t.Error("bytes a refused upload promoted, which only a withdrawn attachment had, are stored after the jobs ran")
		}

		kept := pngBytes(t, 24, 16)
		w.uploaded(w.impl, pa7, "kept.png", kept)
		w.RunJob(t, attach.JobBlobs)
		refused("kept.png", kept)
		if !stored(kept) {
			t.Error("a refused upload's delete took bytes a live attachment holds")
		}
		w.Check(t)
	})
}

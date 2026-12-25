package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
)

// NoticeBudget is the bytes a reply's notices take, the member
// `,"notices":[...]` as it sits in the reply (slice 3 plan, section 5).
const NoticeBudget = 200

// NoticesFunc reads the notices due to a session, within budget bytes, with
// waited true for a read that waits for events (one with wait=), from
// the app's store, moving the session's notice marks.
type NoticesFunc func(ctx context.Context, d deps.Deps, sessionID, actorID string, waited bool, budget int) ([]string, error)

var noticesHook atomic.Pointer[NoticesFunc]

// UseNotices sets the reader of a session's notices, which app wires to
// notice.For; nil removes it.
func UseNotices(f NoticesFunc) {
	if f == nil {
		noticesHook.Store(nil)
		return
	}
	noticesHook.Store(&f)
}

// Notices returns the notice reader UseNotices set, or nil.
func Notices() NoticesFunc {
	if p := noticesHook.Load(); p != nil {
		return *p
	}
	return nil
}

var guardNoticesSplice = guard.Declare("notices_splice",
	"a reply to a session token carries the session's notices, so an agent hears of its lost claims on its next call")

// withNotices adds the notices due to a session token's caller to a JSON
// object reply, as its last member (slice 3 plan, section 2; A4). A reply
// with none due is unchanged, and so is one whose read failed, which is
// logged.
func withNotices(ctx context.Context, d deps.Deps, rep *core.Reply, waited bool, body []byte) []byte {
	read := Notices()
	a := rep.Caller
	if read == nil || a == nil || a.Cred != core.CredSessionToken || a.SessionID == "" || guardNoticesSplice.Off() {
		return body
	}
	trimmed := bytes.TrimRight(body, " \n")
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return body
	}
	texts, err := read(context.WithoutCancel(ctx), d, a.SessionID, a.ID, waited, NoticeBudget)
	if err != nil {
		slog.Warn("notices not read", "session", a.SessionID, "err", err)
		return body
	}
	if len(texts) == 0 {
		return body
	}
	var list bytes.Buffer
	enc := json.NewEncoder(&list)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(texts); err != nil {
		return body
	}
	out := make([]byte, 0, len(trimmed)+list.Len()+12)
	out = append(out, trimmed[:len(trimmed)-1]...)
	if len(bytes.TrimSpace(trimmed[1:len(trimmed)-1])) > 0 {
		out = append(out, ',')
	}
	out = append(out, `"notices":`...)
	out = append(out, bytes.TrimSuffix(list.Bytes(), []byte("\n"))...)
	return append(out, '}')
}

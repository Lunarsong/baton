// Package httpapi is a small net/http layer over the spike's service, enough
// for a client to cancel requests mid-write. Routes follow appendix A2.
// Errors are RFC 9457 problem documents; anything that is not a refusal is a
// 500 with code "internal".
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/guard"
)

// New returns the handler.
func New(s *core.Service) http.Handler {
	h := &handler{s: s}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sessions", h.sessionStart)
	mux.HandleFunc("POST /v1/sessions/{id}/end", h.sessionEnd)
	mux.HandleFunc("POST /v1/workspaces/{ws}/tickets", h.ticketCreate)
	mux.HandleFunc("PATCH /v1/tickets/{id}/summary", h.summaryUpdate)
	mux.HandleFunc("POST /v1/tickets/{id}/claim", h.claimTake)
	mux.HandleFunc("POST /v1/tickets/{id}/claim/takeover", h.claimTakeover)
	mux.HandleFunc("POST /v1/tickets/{id}/claim/release", h.claimRelease)
	mux.HandleFunc("POST /v1/claims/renew", h.claimRenew)
	mux.HandleFunc("GET /v1/workspaces/{ws}/events", h.eventRead)
	return recoverPanics(s, mux)
}

// recoverPanics turns a handler's panic into a counted internal error and,
// if the client is still there, a 500. Without it net/http recovers the
// panic, logs it to stderr and closes the connection, and nothing counts it;
// a panic in a request whose client had already cancelled would go unseen.
func recoverPanics(s *core.Service, next http.Handler) http.Handler {
	if guard.Off("panic_recover") {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler { // a deliberate abort, not a fault
				panic(v)
			}
			msg := fmt.Sprintf("panic serving %s %s: %v", r.Method, r.URL.Path, v)
			s.Stats.RecordInternal(msg)
			writeErr(w, errors.New(msg))
		}()
		next.ServeHTTP(w, r)
	})
}

type handler struct{ s *core.Service }

func bearer(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if t, ok := strings.CutPrefix(a, "Bearer "); ok {
		return t
	}
	return ""
}

const maxBody = 1 << 20

func decode(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return err
	}
	if len(body) > maxBody {
		return &core.Problem{Status: 413, Code: "too_large", Detail: "The body is over 1 MB.", Fix: "Send less."}
	}
	if len(body) == 0 {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return &core.Problem{Status: 400, Code: "validation_failed", Detail: "The body does not match the schema: " + err.Error(),
			Fix: "Correct the body and resend."}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeErr(w http.ResponseWriter, err error) {
	var p *core.Problem
	if errors.As(err, &p) {
		w.Header().Set("Content-Type", "application/problem+json")
		if p.RetryAfterMs > 0 {
			w.Header().Set("Retry-After", strconv.FormatInt((p.RetryAfterMs+999)/1000, 10))
		}
		w.WriteHeader(p.Status)
		_ = json.NewEncoder(w).Encode(p.Body())
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(500)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": 500, "code": "internal", "detail": err.Error(), "retryable": false})
}

func (h *handler) sessionStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ActingRoles map[string]string `json:"acting_roles"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.StartSession(r.Context(), bearer(r), in.ActingRoles)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, out)
}

func (h *handler) sessionEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.EndSession(r.Context(), bearer(r), in.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (h *handler) ticketCreate(w http.ResponseWriter, r *http.Request) {
	var in core.CreateTicketIn
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.CreateTicket(r.Context(), bearer(r), r.PathValue("ws"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	reply(w, out)
}

func reply(w http.ResponseWriter, out *core.Reply) {
	if out.Replayed {
		w.Header().Set("Baton-Replayed", "true")
	}
	writeRaw(w, out.Status, out.Body)
}

func (h *handler) summaryUpdate(w http.ResponseWriter, r *http.Request) {
	var in core.SummaryUpdateIn
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.UpdateSummary(r.Context(), bearer(r), r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	reply(w, out)
}

func (h *handler) claimTake(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TTLs int64 `json:"ttl_s"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.TakeClaim(r.Context(), bearer(r), r.PathValue("id"), in.TTLs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (h *handler) claimTakeover(w http.ResponseWriter, r *http.Request) {
	var in core.TakeoverIn
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.s.Takeover(r.Context(), bearer(r), r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (h *handler) claimRelease(w http.ResponseWriter, r *http.Request) {
	out, err := h.s.ReleaseClaim(r.Context(), bearer(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// claimRenew renews each named ticket: 200 if any renewed, otherwise 409,
// with a result per ticket that embeds the full problem document (A2, B).
func (h *handler) claimRenew(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tickets  []string `json:"tickets"`
		Progress *struct {
			Note string `json:"note"`
		} `json:"progress,omitempty"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if len(in.Tickets) == 0 || len(in.Tickets) > 50 {
		writeErr(w, &core.Problem{Status: 400, Code: "validation_failed", Detail: "tickets names 1 to 50 tickets (the spike renews named tickets only).",
			Fix: "Name the tickets to renew."})
		return
	}
	note := ""
	if in.Progress != nil {
		note = in.Progress.Note
	}
	status := 409
	var results []map[string]any
	for _, t := range in.Tickets {
		out, err := h.s.RenewClaim(r.Context(), bearer(r), t, note)
		if err != nil {
			p := core.AsProblem(err)
			if p == nil {
				writeErr(w, err)
				return
			}
			if p.Status == 401 || p.Status == 503 { // the whole request failed
				writeErr(w, err)
				return
			}
			res := p.Body()
			res["ticket"], res["ok"] = t, false
			results = append(results, res)
			continue
		}
		status = 200
		results = append(results, map[string]any{"ticket": t, "ok": true, "claim_version": out.Claim.Version, "expires_in_s": out.Claim.ExpiresInS})
	}
	writeJSON(w, status, map[string]any{"results": results})
}

// eventRead is the long-poll: GET …/events?after=SEQ&wait=SECONDS&limit=N.
func (h *handler) eventRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// A missing parameter is 0 (the default); one that is not a number is -1,
	// which ReadFeed refuses as out of range (400 validation_failed).
	num := func(name string, bits int) int64 {
		v := q.Get(name)
		if v == "" {
			return 0
		}
		n, err := strconv.ParseInt(v, 10, bits)
		if err != nil {
			return -1
		}
		return n
	}
	after, wait, limit := num("after", 64), num("wait", 32), num("limit", 32)
	p, err := h.s.ReadFeed(r.Context(), bearer(r), r.PathValue("ws"), after, time.Duration(wait)*time.Second, int(limit))
	if r.Context().Err() != nil { // the client is gone: whatever the error, there is no one to answer
		return
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, p)
}

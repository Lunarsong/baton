package main

// Slice 2d's part of the soak (slice 2d plan, sections 3, 7 and 11):
// changing a workflow with tickets in it, raced in a workspace of its own,
// PW, so that the move prediction of PA's and PB's fixed workflows holds.
// PW's workflow is Basic with a state the races remove and add back,
// staging: anyone moves a ticket from backlog into it, and a person sends
// one back, its approving edge, so it may await a person; approved leads
// back to backlog.
//
// Lead's web sessions change PW's config, whole, against its version: they
// remove staging with a state map to backlog or to awaiting-approval (to
// awaiting-approval while staging awaits a person, since a map never
// reaches the removed state's Approve), or with no map, refused
// state_in_use while staging holds tickets; turn awaits_human on staging
// on and off with tickets in it; and add staging back. Agents and people
// race them with moves into staging, each order counted: a move that
// commits first is remapped with the state, and one that comes second is
// refused transition_not_allowed, which the soak accepts only when staging
// was gone when it read the ticket or PW's config changed since. Agents
// race them with handoff.write carrying the same move; people send tickets
// back, approve those a remap put in awaiting-approval, and move approved
// tickets back to backlog. After every round, at the round's own time, the
// app's config checks run: every ticket in a state of its workspace's
// config (ticket_state_known), every remap after a config.changed of its
// config_version in the same command, every config rebuilt from its
// events; and slice 2c's wait checks hold one open approval wait per ticket
// in a state that awaits a person, through the remaps and toggles. At the
// end, one change remaps 1,000 tickets, the most one change moves, and the
// report gives its time.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/check"
)

const (
	remapWS = "PW"      // the races' workspace, outside s.wsKeys
	staging = "staging" // the state the races remove and add back
	// atCap is the most tickets one change remaps (remap_too_large above).
	atCap = 1000
	// groupConfig is the group of workspace's config checks, section 3's
	// two among them (the soak may not import workspace).
	groupConfig = "config"
)

// remapPart is what the soak keeps of PW.
type remapPart struct {
	id      int64
	tickets []ticketRef
	// limit is PW's limits.workspace, the Basic seed's: the most claims
	// its agents hold at once, a person's counted against none (R480).
	limit int
	timed *RemapTiming
	// writeTimeout is the timed remap's own write time-out (R189), which
	// the engine's WriteTimeout hook gives config.change while timing is
	// set, around that one call.
	writeTimeout time.Duration
	timing       atomic.Bool
}

// RemapTiming is the report's remap at the cap: one config.change moving
// atCap tickets out of a removed state.
type RemapTiming struct {
	Tickets        int     `json:"tickets"`
	Status         int     `json:"status"`
	Code           string  `json:"code,omitempty"`
	Remapped       int     `json:"remapped"`
	Ms             float64 `json:"ms"`
	WriteTimeoutMs int64   `json:"write_timeout_ms"`
}

// remapVerdict is the timed remap's failure, or "" when every ticket in
// staging, atCap of them, was remapped. A refusal is a failure, a 503 busy
// among them: the remap has its own write time-out (R189).
func remapVerdict(n, want, status int, code string, body []byte, remapped int) string {
	if code != "" {
		return fmt.Sprintf("pw: the remap of %d tickets: %d %s: %.300s", n, status, code, body)
	}
	if n != want || remapped != n {
		return fmt.Sprintf("pw: the remap at the cap: %d tickets in staging, %d remapped, want %d", n, remapped, want)
	}
	return ""
}

// pwConfig is config.get's answer.
type pwConfig struct {
	ConfigVersion int64          `json:"config_version"`
	Config        map[string]any `json:"config"`
}

// remapCreate makes PW, by lead: Basic with the soak's labels and
// authority, staging, and approved's move back to backlog.
func (s *soak) remapCreate() {
	lead := s.lead.c
	s.call(lead, "workspace.create", nil, map[string]any{"key": remapWS, "name": "Project W", "admin": leadHandle}, http.StatusCreated)
	got := decode[pwConfig](s.call(lead, "config.get", map[string]string{"ws": remapWS}, nil, http.StatusOK))
	if l, ok := got.Config["limits"].(map[string]any); ok {
		n, _ := l["workspace"].(float64)
		s.rm.limit = int(n)
	}
	got.Config["labels"] = labels
	withAuthority(got.Config)
	wf := wfOf(got.Config)
	wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"approved"}, "to": "backlog"})
	withStaging(got.Config)
	s.call(lead, "config.change", map[string]string{"ws": remapWS}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}, http.StatusOK)
	fatal(s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT id FROM workspace WHERE key = ?", remapWS).Scan(&s.rm.id))
}

// remapPool creates PW's twelve tickets, by lead.
func (s *soak) remapPool() {
	for i := 0; i < 12; i++ {
		ack := decode[api.TicketCreateOut](s.call(s.lead.c, "ticket.create", map[string]string{"ws": remapWS},
			map[string]any{"idempotency_key": fmt.Sprintf("pool:%s:%d", remapWS, i), "title": fmt.Sprintf("Workflow case %d", i+1)}, http.StatusCreated))
		s.rm.tickets = append(s.rm.tickets, refOf(ack.Ticket.Key))
	}
}

func refOf(key string) ticketRef {
	ws, num, _ := strings.Cut(key, "-")
	var n int64
	fmt.Sscan(num, &n)
	return ticketRef{ws: ws, number: n, key: key}
}

func wfOf(cfg map[string]any) map[string]any {
	wf, _ := cfg["workflow"].(map[string]any)
	return wf
}

// stagingOf reports whether cfg has staging, and whether it awaits a person.
func stagingOf(cfg map[string]any) (has, awaits bool) {
	states, _ := wfOf(cfg)["states"].([]any)
	for _, x := range states {
		if st, _ := x.(map[string]any); st["name"] == staging {
			a, _ := st["awaits_human"].(bool)
			return true, a
		}
	}
	return false, false
}

// withStaging adds staging, its move in from backlog and its send back.
func withStaging(cfg map[string]any) {
	wf := wfOf(cfg)
	wf["states"] = append(wf["states"].([]any), map[string]any{"name": staging, "category": "active", "label": "Staging"})
	wf["transitions"] = append(wf["transitions"].([]any),
		map[string]any{"from": []any{"backlog"}, "to": staging},
		map[string]any{"from": []any{staging}, "to": "backlog", "label": "send back", "guards": map[string]any{"human_only": true}})
}

// withoutStaging removes staging and every move into or out of it.
func withoutStaging(cfg map[string]any) {
	wf := wfOf(cfg)
	var states, trans []any
	for _, x := range wf["states"].([]any) {
		if st, _ := x.(map[string]any); st["name"] != staging {
			states = append(states, x)
		}
	}
	for _, x := range wf["transitions"].([]any) {
		tr, _ := x.(map[string]any)
		if tr["to"] == staging {
			continue
		}
		from, _ := tr["from"].([]any)
		var kept []any
		for _, f := range from {
			if f != staging {
				kept = append(kept, f)
			}
		}
		if len(kept) > 0 {
			tr["from"] = kept
			trans = append(trans, tr)
		}
	}
	wf["states"], wf["transitions"] = states, trans
}

// setAwaits turns awaits_human on staging on or off.
func setAwaits(cfg map[string]any, on bool) {
	for _, x := range wfOf(cfg)["states"].([]any) {
		if st, _ := x.(map[string]any); st["name"] == staging {
			if on {
				st["awaits_human"] = true
			} else {
				delete(st, "awaits_human")
			}
		}
	}
}

// remapCheckGroups are the groups of the checks each round runs here:
// section 3's two (ticket_state_known and the remaps' order) are
// workspace's config checks.
var remapCheckGroups = map[string]bool{groupConfig: true}

// checkRemaps runs the round's config checks.
func (s *soak) checkRemaps(ctx context.Context, q queryer) []error {
	var cs []check.Check
	for _, c := range s.app.Checks() {
		if remapCheckGroups[c.Group] {
			cs = append(cs, c)
		}
	}
	if err := check.Run(ctx, q, cs); err != nil {
		return []error{fmt.Errorf("configs and remaps: %w", err)}
	}
	return nil
}

// remapOp runs one of slice 2d's races.
func (s *soak) remapOp(ctx context.Context, w *worker, ses session, op string) (string, bool) {
	switch op {
	case "pw.config":
		if w.slot.handle != leadHandle {
			return s.pwMove(ctx, w, ses), true
		}
		return s.pwChange(ctx, w, ses), true
	case "pw.move":
		return s.pwMove(ctx, w, ses), true
	case "pw.handoff":
		if w.slot.human {
			return s.pwMove(ctx, w, ses), true
		}
		return s.pwHandoff(ctx, w, ses), true
	}
	return "", false
}

// pwRead is a PW ticket as read with PW's config, in one statement.
type pwRead struct {
	t       ticketRef
	state   string
	version int64
	cfgVer  int64
	staging bool // the config had staging
}

func (s *soak) pwRead(w *worker) (pwRead, bool) {
	r := pwRead{t: s.rm.tickets[w.rng.IntN(len(s.rm.tickets))]}
	var raw string
	err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT t.state, t.version, ws.config_version, ws.config
		FROM ticket t JOIN workspace ws ON ws.id = t.workspace_id WHERE t.workspace_id = ? AND t.number = ?`, s.rm.id, r.t.number).
		Scan(&r.state, &r.version, &r.cfgVer, &raw)
	if err != nil {
		s.bad("pw: reading %s: %v", r.t.key, err)
		return r, false
	}
	var cfg struct {
		Workflow struct {
			States []struct {
				Name string `json:"name"`
			} `json:"states"`
		} `json:"workflow"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		s.bad("pw: decoding PW's config: %v", err)
		return r, false
	}
	for _, st := range cfg.Workflow.States {
		r.staging = r.staging || st.Name == staging
	}
	return r, true
}

// pwNow reads PW's config version and a ticket's version.
func (s *soak) pwNow(t ticketRef) (cfgVer, version int64) {
	_ = s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT ws.config_version, t.version
		FROM ticket t JOIN workspace ws ON ws.id = t.workspace_id WHERE t.workspace_id = ? AND t.number = ?`, s.rm.id, t.number).
		Scan(&cfgVer, &version)
	return cfgVer, version
}

// intoStagingRefused checks a move into staging refused
// transition_not_allowed: staging was gone when the ticket was read, or
// PW's config changed since (the removal committed between the read and
// the move).
func (s *soak) intoStagingRefused(op string, r pwRead, body []byte) {
	cfgVer, _ := s.pwNow(r.t)
	switch {
	case !r.staging:
		s.checked("pw: " + op + " into staging while it was removed, refused")
	case cfgVer > r.cfgVer:
		s.checked("pw: " + op + " into staging after a removal that raced it, refused")
	default:
		s.bad("pw: %s of %s into staging refused transition_not_allowed with staging in config version %d, unchanged: %.300s", op, r.t.key, r.cfgVer, body)
	}
}

// conflicted checks a version_conflict: the ticket moved on since it was
// read.
func (s *soak) conflicted(op string, r pwRead, body []byte) {
	if _, v := s.pwNow(r.t); v == r.version {
		s.bad("pw: %s of %s refused version_conflict at version %d, unchanged: %.300s", op, r.t.key, r.version, body)
	}
}

// pwMove moves a PW ticket on: backlog into staging, staging back (a
// person's), awaiting-approval to approved (a person's approve), approved
// back to backlog.
func (s *soak) pwMove(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	r, ok := s.pwRead(w)
	if !ok {
		return ""
	}
	var to string
	switch r.state {
	case "backlog":
		to = staging
	case staging, "approved":
		to = "backlog"
	case "awaiting-approval":
		to = "approved"
	default:
		s.bad("pw: %s is in %s, which no race or remap puts it in", r.t.key, r.state)
		return ""
	}
	approving := r.state == staging || r.state == "awaiting-approval"
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:pw:%d", w.id, w.next), "expected_version": r.version, "to": to}
	op := "ticket.transition"
	var before pwClaimRead
	if !sl.human && to == staging {
		// An agent moves into an active state under its claim (slice 3).
		op = "claim.take"
		delete(body, "to")
		body["move_to"] = to
		before = s.pwClaims()
	}
	res, code := s.answerKeyed(ctx, ses.c, op, map[string]string{"key": r.t.key}, body)
	var b []byte
	if res != nil {
		b = res.Body
	}
	switch {
	case code == "":
		if approving && !sl.human {
			s.bad("pw: %s moved %s from %s to %s, a person's move", sl.handle, r.t.key, r.state, to)
		}
		s.checked("pw: a move from " + r.state + " to " + to)
	case code == "cancelled" || code == "transport":
	case code == "transition_not_allowed" && to == staging:
		s.intoStagingRefused("a move", r, b)
	case code == "version_conflict":
		s.conflicted("a move", r, b)
	case code == "human_only" && approving && !sl.human:
		s.checked("pw: an agent's approving move, refused human_only")
	case code == "claim_held" && op == "claim.take":
		s.checked("pw: an agent's claim with its move into staging, held by another session")
	case code == "idle" && op == "claim.take":
		// The agent's last run on the ticket stopped at an idle limit, which
		// bars its claims there for a while (plan section 2's claim.take).
		s.checked("pw: an agent's claim with its move into staging, refused idle")
	case code == "wip_limit_reached" && op == "claim.take":
		var got struct{ Held, Limit int }
		json.Unmarshal(b, &got)
		if v := pwLimitVerdict(s.rm.limit, got.Held, got.Limit, before, s.pwClaims()); v != "" {
			s.bad("pw: %s's claim of %s with its move into staging refused wip_limit_reached: %s: %.300s", sl.handle, r.t.key, v, b)
		} else {
			s.checked("pw: an agent's claim with its move into staging, refused at PW's claim limit")
		}
	case slices.Contains(leaseCodes, code) && !sl.human && !s.pwHolds(r.t, ses.sid):
		s.checked("pw: an agent's move without the claim, refused " + code)
	default:
		s.want(op, sl, code, res)
	}
	return code
}

// pwClaimRead is PW's claims as its workspace limit reads them: every
// claim's id, state, version and lease end, its session's end and whether
// it is live, and how many of the live ones are agents'.
type pwClaimRead struct {
	rows []string
	live int
}

// pwClaims reads PW's claims at the clock's now. Claim rows are never
// deleted, so a claim taken or ended between two reads shows as a change.
func (s *soak) pwClaims() pwClaimRead {
	now := s.clock.NowMs()
	var r pwClaimRead
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), `SELECT c.id, c.state, c.version, c.expires_at,
		s.ended_at IS NOT NULL, c.human, c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?
		FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? ORDER BY c.id`, now, now, s.rm.id)
	if err != nil {
		s.bad("pw: reading its claims: %v", err)
		return r
	}
	defer rows.Close()
	for rows.Next() {
		var id, state string
		var version, expires int64
		var ended, human, live bool
		if err := rows.Scan(&id, &state, &version, &expires, &ended, &human, &live); err != nil {
			s.bad("pw: reading its claims: %v", err)
			return r
		}
		r.rows = append(r.rows, fmt.Sprintf("%s %s %d %d %v %v", id, state, version, expires, ended, live))
		if live && !human {
			r.live++
		}
	}
	return r
}

// pwLimitVerdict judges an agent's claim in PW refused wip_limit_reached:
// "" when it is R480's refusal, else what is wrong with it. limit is PW's
// limits.workspace; held and got are the answer's count and limit; before
// and after are PW's claims read around the call. The refusal is called
// for when PW's agents held its limit of live claims; a claim taken or
// ended during the call, by another worker, may explain it otherwise.
func pwLimitVerdict(limit, held, got int, before, after pwClaimRead) string {
	switch {
	case limit <= 0:
		return "PW has no workspace limit"
	case got != limit:
		return fmt.Sprintf("the answer's limit is %d, PW's is %d", got, limit)
	case held < limit:
		return fmt.Sprintf("the answer holds %d, under the limit of %d", held, limit)
	case before.live < limit && slices.Equal(before.rows, after.rows):
		return fmt.Sprintf("PW's agents held %d live claims, under its limit of %d, and its claims did not change during the call", before.live, limit)
	}
	return ""
}

// pwHolds reports whether session sid holds a PW ticket's live claim.
func (s *soak) pwHolds(t ticketRef, sid string) bool {
	now := s.clock.NowMs()
	var n int
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM claim c JOIN ticket t ON t.workspace_id = c.workspace_id
		AND t.id = c.ticket_id JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? AND t.number = ? AND c.session_id = ?
		AND c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?`, s.rm.id, t.number, sid, now, now).Scan(&n); err != nil {
		s.bad("pw: reading %s's claim: %v", t.key, err)
	}
	return n > 0
}

// pwHandoff writes an agent's hand-off on a PW ticket, carrying its move
// into staging when it is in backlog.
func (s *soak) pwHandoff(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	r, ok := s.pwRead(w)
	if !ok {
		return ""
	}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:pwh:%d", w.id, w.next), "stopped_at": "Stopped at the soak's step.",
		"next": []string{"Move it on."}}
	moving := r.state == "backlog"
	if moving {
		body["transition"] = map[string]any{"expected_version": r.version, "to": staging}
	}
	if !sl.human {
		body["release"] = true // the agent's claim ends with its hand-off
	}
	res, code := s.answerKeyed(ctx, ses.c, "handoff.write", map[string]string{"key": r.t.key}, body)
	var b []byte
	if res != nil {
		b = res.Body
	}
	switch {
	case code == "" && moving:
		s.checked("pw: a hand-off with its move into staging")
	case code == "":
		s.checked("pw: a hand-off")
	case code == "cancelled" || code == "transport":
	case code == "transition_not_allowed" && moving:
		s.intoStagingRefused("a hand-off's move", r, b)
	case code == "version_conflict" && moving:
		s.conflicted("a hand-off's move", r, b)
	case slices.Contains(leaseCodes, code) && !sl.human && !s.pwHolds(r.t, ses.sid):
		s.checked("pw: an agent's hand-off without the claim, refused " + code)
	default:
		s.want("handoff.write", sl, code, res)
	}
	return code
}

// pwChange is lead's change of PW's config: staging removed with a map or
// without one, its awaits_human turned over, or staging added back.
func (s *soak) pwChange(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	a := s.send(ctx, ses.c, "config.get", map[string]string{"ws": remapWS}, nil)
	if code := s.record("config.get", "first", nil, &a); code != "" {
		if code != "cancelled" && code != "transport" {
			s.want("config.get", sl, code, a.res)
		}
		return code
	}
	var got pwConfig
	if !s.unmarshal("config.get", a.res.Body, &got) {
		return ""
	}
	has, awaits := stagingOf(got.Config)
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:pwc:%d", w.id, w.next), "expected_version": got.ConfigVersion, "config": got.Config}
	var kind string
	switch n := w.rng.IntN(20); {
	case !has:
		withStaging(got.Config)
		kind = "added back"
	case n < 3:
		withoutStaging(got.Config)
		kind = "removed with no map"
	case n < 13:
		to := "backlog"
		if awaits || w.rng.IntN(2) == 0 {
			to = "awaiting-approval"
		}
		withoutStaging(got.Config)
		body["state_map"] = map[string]string{staging: to}
		kind = "removed to " + to
	default:
		setAwaits(got.Config, !awaits)
		kind = "awaits_human turned off"
		if !awaits {
			kind = "awaits_human turned on"
		}
	}
	if awaits && kind != "awaits_human turned off" {
		kind += ", awaiting a person"
	}
	res, code := s.answerKeyed(ctx, ses.c, "config.change", map[string]string{"ws": remapWS}, body)
	switch {
	case code == "":
		var out api.ConfigChangeOut
		if !s.unmarshal("config.change", res.Body, &out) {
			return ""
		}
		s.checked("pw: staging " + kind)
		switch {
		case strings.HasPrefix(kind, "removed with no map") && out.Remapped > 0:
			s.bad("pw: staging removed with no map remapped %d tickets: %.300s", out.Remapped, res.Body)
		case out.Remapped > 0:
			s.checked("pw: a removal remapped tickets that moves had put in staging")
		}
	case code == "cancelled" || code == "transport":
	case code == "config_invalid" && strings.HasPrefix(kind, "removed with no map") && bytes.Contains(res.Body, []byte(`"state_in_use"`)):
		s.checked("pw: a removal with no map, refused state_in_use")
	default:
		s.want("config.change", sl, code, res, "version_conflict")
	}
	return code
}

// pwGet reads PW's config as lead, after the rounds.
func (s *soak) pwGet() (pwConfig, bool) {
	res := s.until(s.lead.c, "config.get", map[string]string{"ws": remapWS}, nil, http.StatusOK)
	if res == nil {
		return pwConfig{}, false
	}
	return decode[pwConfig](res), true
}

// pwInStaging counts PW's tickets in staging.
func (s *soak) pwInStaging() int {
	var n int
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ticket WHERE workspace_id = ? AND state = ?",
		s.rm.id, staging).Scan(&n); err != nil {
		s.bad("pw: counting staging: %v", err)
	}
	return n
}

// remapTimed runs after the rounds, with no stalls: lead adds staging back
// if a race removed it, with no person awaited; fills it to atCap tickets,
// each created in backlog and moved in; and removes it with a map to
// backlog, once, timed. Any answer but 200 moving atCap tickets, or a 503
// busy when the soak's write time-out fires, is unexpected.
func (s *soak) remapTimed() {
	got, ok := s.pwGet()
	if !ok {
		return
	}
	if has, awaits := stagingOf(got.Config); !has || awaits {
		if has {
			setAwaits(got.Config, false)
		} else {
			withStaging(got.Config)
		}
		if s.until(s.lead.c, "config.change", map[string]string{"ws": remapWS},
			map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}, http.StatusOK) == nil {
			return
		}
	}
	need := atCap - s.pwInStaging()
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res := s.until(s.lead.c, "ticket.create", map[string]string{"ws": remapWS},
					map[string]any{"idempotency_key": fmt.Sprintf("cap:%d", i), "title": fmt.Sprintf("Remap case %d", i+1)}, http.StatusCreated)
				if res == nil {
					continue
				}
				ack := decode[api.TicketCreateOut](res)
				s.until(s.lead.c, "ticket.transition", map[string]string{"key": ack.Ticket.Key},
					map[string]any{"idempotency_key": fmt.Sprintf("cap:%d:in", i), "expected_version": ack.Ticket.Version, "to": staging}, http.StatusOK)
			}
		}()
	}
	for i := range need {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	n := s.pwInStaging()
	if got, ok = s.pwGet(); !ok {
		return
	}
	withoutStaging(got.Config)
	t0 := time.Now()
	s.rm.timing.Store(true)
	res, err := s.lead.c.Call(context.Background(), "config.change", map[string]string{"ws": remapWS},
		map[string]any{"expected_version": got.ConfigVersion, "config": got.Config, "state_map": map[string]string{staging: "backlog"}})
	s.rm.timing.Store(false)
	elapsed := time.Since(t0)
	if err != nil {
		s.bad("pw: the remap at the cap: transport: %v", err)
		return
	}
	code := s.record("config.change", "at the cap", res, nil)
	t := &RemapTiming{Tickets: n, Status: res.Status, Code: code, Ms: ms(elapsed), WriteTimeoutMs: s.rm.writeTimeout.Milliseconds()}
	s.rm.timed = t
	if code == "" {
		var out api.ConfigChangeOut
		if s.unmarshal("config.change", res.Body, &out) {
			t.Remapped = out.Remapped
		}
	}
	if msg := remapVerdict(n, atCap, res.Status, code, res.Body, t.Remapped); msg != "" {
		s.bad("%s", msg)
	}
}

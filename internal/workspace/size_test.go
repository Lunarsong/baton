package workspace_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// The golden sizes of the workspace, config and member operations
// (appendix C2, plan section 9), at the write limits: workspace keys of 10
// characters, names of 80 in the script, handles, host labels and role
// labels of 40, and 20 role labels on one membership.

// script is the text a golden-size world fills its free text with: Latin,
// a three-byte script, and characters JSON escapes.
type script struct{ name, fill string }

var scripts = []script{
	{"latin", "x"},
	{"three-byte", "漢"},
	{"escaped", "\"\\<&\x01"},
}

// text returns n characters: tag, then the script's fill.
func (s script) text(tag string, n int) string {
	r, f := []rune(tag), []rune(s.fill)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// called is text for a name, a workspace's or one of its config's, which holds no control character: a
// quote stands in for each.
func (s script) called(tag string, n int) string {
	return strings.ReplaceAll(s.text(tag, n), "\x01", "\"")
}

// long is a 40-character handle, host label or role label: their patterns
// are Latin.
func long(tag string) string { return tag + strings.Repeat("x", 40-len(tag)) }

// The budgets (appendix C2; plan section 9).
const (
	ackBudget     = 200
	refusalBudget = 1536
)

// refusalSize is a refusal's size as sent, less its current member, which
// uses the object's compact form (appendix C2).
func refusalSize(t *testing.T, r *apitest.Response) int {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(r.Body, &doc); err != nil {
		t.Fatalf("refusal: %v\n%s", err, r.Body)
	}
	delete(doc, "current")
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return len(b)
}

// TestGoldenSizes: every write acknowledgement of the package, and its
// keyed replay, is at most 200 bytes; every refusal it returns is at most
// 1.5 KB, less current. A version conflict after eleven changes by
// 40-character handles fits by listing fewer of its 10 events since, and
// counts the rest under "omitted" (appendix C2; core's CheckVersion).
func TestGoldenSizes(t *testing.T) {
	for _, s := range scripts {
		t.Run(s.name, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				goldenSizes(t, engine, s)
			})
		})
	}
}

func goldenSizes(t *testing.T, engine store.Engine, s script) {
	w := apitest.New(t, engine)
	lead := w.Lead()
	acks := map[string]*apitest.Response{}
	refusals := map[string]*apitest.Response{}

	// Six human admins with 40-character handles and 80-character display
	// names, and a member.
	var admins []*apitest.Client
	var handles []string
	for i := 0; i < 6; i++ {
		h := long(fmt.Sprintf("admin-%d-", i))
		handles = append(handles, h)
		admins = append(admins, w.Human(h, apitest.Member))
		exec(t, w, "UPDATE actor SET display_name = ? WHERE handle = ?", s.text(fmt.Sprintf("d%d", i), 80), h)
	}
	memberHandle := long("member-")
	member := w.Human(memberHandle, apitest.Member)
	agentHandle := long("impl-")
	agent := w.Agent(agentHandle, long("box-"), long("role-"))

	key, key2 := "ABCDEFGHIJ", "ABCDEFGHIK"
	body := map[string]any{"idempotency_key": strings.Repeat("k", 128), "key": key, "name": s.called("n", 80), "admin": handles[0]}
	acks["workspace.create"] = lead.Call("workspace.create", nil, body).WantStatus(t, http.StatusCreated)
	acks["workspace.create replayed"] = lead.Call("workspace.create", nil, body).WantStatus(t, http.StatusOK)
	lead.Call("workspace.create", nil, map[string]any{"key": key2, "name": s.called("m", 80), "admin": handles[0]}).WantStatus(t, http.StatusCreated)

	a0 := admins[0]
	for i := 1; i < 6; i++ {
		b := map[string]any{"idempotency_key": strings.Repeat(fmt.Sprint(i), 128), "handle": handles[i], "access": "admin"}
		r := a0.Call("member.add", apitest.P{"ws": key}, b).WantStatus(t, http.StatusCreated)
		if i == 1 {
			acks["member.add"] = r
			acks["member.add replayed"] = a0.Call("member.add", apitest.P{"ws": key}, b).WantStatus(t, http.StatusOK)
		}
	}
	var roles []string
	for i := 0; i < 20; i++ {
		roles = append(roles, long(fmt.Sprintf("r%02d-", i)))
	}
	a0.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": agentHandle, "access": "agent", "roles": roles}).WantStatus(t, http.StatusCreated)
	a0.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": memberHandle, "access": "member", "roles": roles}).WantStatus(t, http.StatusCreated)

	// Eleven updates by admins with 40-character handles, so that a stale
	// update has the most events since.
	v := memberVersion(t, w, a0, key, agentHandle)
	for i := 0; i < 11; i++ {
		rs := append([]string(nil), roles...)
		rs[0] = long(fmt.Sprintf("u%02d-", i))
		r := admins[i%6].Call("member.update", apitest.P{"ws": key, "handle": agentHandle}, map[string]any{"expected_version": v, "roles": rs}).
			WantStatus(t, http.StatusOK)
		acks["member.update"] = r
		v++
	}
	refusals["version_conflict"] = a0.Call("member.update", apitest.P{"ws": key, "handle": agentHandle}, map[string]any{"expected_version": 1, "roles": roles})
	refusals["version_conflict"].WantProblem(t, 409, "version_conflict")

	cfg := workflow.Basic()
	for i := 0; i < 20; i++ {
		cfg.Labels = append(cfg.Labels, s.called(fmt.Sprintf("l%02d", i), 40))
	}
	acks["config.change"] = a0.Call("config.change", apitest.P{"ws": key}, map[string]any{"expected_version": 1, "config": cfg}).WantStatus(t, http.StatusOK)
	acks["member.remove"] = a0.Call("member.remove", apitest.P{"ws": key, "handle": agentHandle},
		map[string]any{"expected_version": v, "reason": s.text("why", 200)}).WantStatus(t, http.StatusOK)

	// Refusals.
	refusals["last_admin"] = a0.Call("member.remove", apitest.P{"ws": key2, "handle": handles[0]}, map[string]any{"expected_version": 1})
	refusals["last_admin"].WantProblem(t, 422, "last_admin")
	refusals["access_required"] = member.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": agentHandle, "access": "agent"})
	refusals["access_required"].WantProblem(t, 403, "access_required")
	refusals["human_only"] = agent.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": 1, "config": cfg})
	refusals["human_only"].WantProblem(t, 403, "human_only")
	refusals["validation_failed"] = a0.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": handles[1], "access": "member"})
	refusals["validation_failed"].WantProblem(t, 400, "validation_failed")
	refusals["invalid_reference"] = a0.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": long("nobody-"), "access": "member"})
	refusals["invalid_reference"].WantProblem(t, 422, "invalid_reference")
	bad := cfg
	bad.Workflow.Initial = s.text("i", 40)
	refusals["config_invalid"] = a0.Call("config.change", apitest.P{"ws": key}, map[string]any{"expected_version": 2, "config": bad})
	refusals["config_invalid"].WantProblem(t, 422, "config_invalid")
	// Forty problems, each naming a 40-character label in the script: the
	// refusal lists those that fit and names config.validate for the rest
	// (slice 1 ruling R14).
	many := cfg
	many.Labels = nil
	for i := 0; i < 41; i++ {
		many.Labels = append(many.Labels, s.called("dup", 40))
	}
	refusals["config_invalid (forty problems)"] = a0.Call("config.change", apitest.P{"ws": key}, map[string]any{"expected_version": 2, "config": many})
	if p := refusals["config_invalid (forty problems)"].WantProblem(t, 422, "config_invalid"); !strings.Contains(p.Fix, "config.validate") {
		t.Errorf("config_invalid with forty problems: fix %q names no config.validate", p.Fix)
	}
	refusals["not_found"] = a0.Call("member.update", apitest.P{"ws": key, "handle": long("nobody-")}, map[string]any{"expected_version": 1, "access": "member"})
	refusals["not_found"].WantProblem(t, 404, "not_found")

	for name, r := range acks {
		if n := len(r.Body); n > ackBudget {
			t.Errorf("%s: a %d-byte acknowledgement, over %d: %s", name, n, ackBudget, r.Body)
		}
	}
	for name, r := range refusals {
		n := refusalSize(t, r)
		if n > refusalBudget {
			t.Errorf("%s: a %d-byte refusal, over %d: %.300s", name, n, refusalBudget, r.Body)
		}
	}
	var p problem.Problem
	var omitted struct {
		Omitted map[string]int `json:"omitted"`
	}
	for _, v := range []any{&p, &omitted} {
		if err := json.Unmarshal(refusals["version_conflict"].Body, v); err != nil {
			t.Fatal(err)
		}
	}
	if n, o := len(p.EventsSince), omitted.Omitted["events_since"]; n == 0 || o == 0 || n+o != 10 {
		t.Errorf("version_conflict lists %d events since and omits %d, want 10 in all, some left out to fit", n, o)
	}
	if testing.Verbose() {
		for name, r := range acks {
			t.Logf("ack %-26s %4d bytes", name, len(r.Body))
		}
		for name, r := range refusals {
			t.Logf("refusal %-22s %4d bytes", name, refusalSize(t, r))
		}
	}
}

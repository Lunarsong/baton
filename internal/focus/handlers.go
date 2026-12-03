package focus

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardEditOnly = guard.Declare("focus_edit_only",
		"the focus changes only at the arcs permission's edit level: a person at edit or an admin; propose only validates and proposes")
	guardPause = guard.Declare("pause_notice",
		"a holder of work under an arc a focus change pauses is not told to finish its step and hand off: an agent's session in its notices, a person in the bell (arcs plan, section 4; R237)")
)

// Module returns the package's plug-in for internal/app: focus.get,
// focus.change and focus.validate (arcs plan, section 2), its checks
// (check.go), and arc_type.upgrade, which its start runs in each workspace
// migration 11102 marked (upgrade.go).
func Module() deps.Module {
	return deps.Module{Name: "focus", Bind: bind, Checks: Checks(),
		Start: func(ctx context.Context, d deps.Deps) error { return upgradeArcTypes(ctx, d.Core, d.Store) }}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindRead(r, "focus.get", get)
	core.BindWrite(r, "focus.change", changeHandler())
	core.BindRead(r, "focus.validate", validate)
	core.UseProposedCheck("focus.change", checkProposed)
	core.BindWrite(r, "arc_type.upgrade", core.Write[api.ArcTypeUpgradeIn, struct{}, api.ArcTypeUpgradeOut]{Apply: upgradeArcType})
}

// checkProposed is focus.change's rules over a proposed focus (R256, arcs
// B1-G37): proposal.create refuses one its approval would be refused for,
// 422 focus_invalid with the same violations, when it is made.
func checkProposed(c *core.Cmd, in any) ([]*problem.Problem, error) {
	fc, ok := in.(*api.FocusChangeIn)
	if !ok {
		return nil, fmt.Errorf("focus.change's proposed input is %T", in)
	}
	s, err := load(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	k, err := check(c.Ctx, c.Q, c.WS, c.WSKey, c.Now, &fc.Body, s.f)
	if err != nil || len(k.problems) == 0 {
		return nil, err
	}
	return []*problem.Problem{invalid(c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit}), c.WSKey, k.problems)}, nil
}

// stored is the focus row: the focus at its version (0 and empty while
// none is set) and its last change.
type stored struct {
	f         Focus
	updatedAt int64
	updatedBy string
}

func load(ctx context.Context, q store.Queryer, ws int64) (*stored, error) {
	var (
		s    stored
		body string
	)
	err := q.QueryRowContext(ctx, `SELECT f.body, f.version, f.updated_at, COALESCE(a.handle, f.updated_by) FROM focus f
		LEFT JOIN actor a ON a.id = f.updated_by WHERE f.workspace_id = ?`, ws).Scan(&body, &s.f.Version, &s.updatedAt, &s.updatedBy)
	if store.IsNoRows(err) {
		return &s, nil
	}
	if err != nil {
		return nil, err
	}
	v := s.f.Version
	if s.f, err = Decode([]byte(body), v); err != nil {
		return nil, fmt.Errorf("workspace %d: focus: %w", ws, err)
	}
	return &s, nil
}

// config is the workspace's config: its limits.workspace is the focus's
// capacity (R186), and its arc type and arc workflow say which tickets
// are arcs and which are closed.
func config(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}

// named is every arc key a focus names: Now, Next, the paused arcs and
// their exceptions.
func named(f Focus) []string {
	var out []string
	for _, p := range f.Now {
		out = append(out, p.Arc)
	}
	for _, p := range f.Next {
		out = append(out, p.Arc)
	}
	for _, p := range f.Paused {
		out = append(out, p.Arc)
		out = append(out, p.Except...)
	}
	return out
}

// refs reads what Validate needs of each key: whether it is a ticket of
// the workspace, an arc and closed, and its parent's key, with every
// ticket up its parent links, so that an exception is found inside its
// paused arc. A key of another workspace or of no ticket is left out, so
// Validate reports it arc_unknown.
func refs(ctx context.Context, q store.Queryer, ws int64, wsKey string, cfg *workflow.Config, keys []string) (map[string]ArcRef, error) {
	closed := closedArcStates(cfg)
	out := map[string]ArcRef{}
	for _, key := range keys {
		n, err := strconv.ParseInt(strings.TrimPrefix(key, wsKey+"-"), 10, 64)
		if err != nil || !strings.HasPrefix(key, wsKey+"-") {
			continue
		}
		where, arg := "number = ?", any(n)
		for steps := 0; steps < 100; steps++ {
			var (
				number      int64
				typ, state  string
				parent      sql.NullString
				parentRefNo sql.NullInt64
			)
			err := q.QueryRowContext(ctx, `SELECT t.number, t.type, t.state, t.parent_id, p.number FROM ticket t
				LEFT JOIN ticket p ON p.id = t.parent_id WHERE t.workspace_id = ? AND t.`+where, ws, arg).
				Scan(&number, &typ, &state, &parent, &parentRefNo)
			if store.IsNoRows(err) {
				break
			}
			if err != nil {
				return nil, err
			}
			k := wsKey + "-" + strconv.FormatInt(number, 10)
			if _, ok := out[k]; ok {
				break
			}
			r := ArcRef{Key: k, Arc: typ == cfg.ArcType()}
			r.Closed = r.Arc && closed[state]
			if parentRefNo.Valid {
				r.Parent = wsKey + "-" + strconv.FormatInt(parentRefNo.Int64, 10)
			}
			out[k] = r
			if !parent.Valid || parent.String == "" {
				break
			}
			where, arg = "id = ?", any(parent.String)
		}
	}
	return out, nil
}

// fromBody is the focus a body asks for, as the row stores it. now_max is
// stored explicitly (DefaultNowMax when absent), so replay rebuilds it.
// An arc entering Now with at least 0 takes 1 (BAT-D38): the body's
// at_least omits 0, so 0 and absent are one value (B1-G3); an arc
// already in Now keeps what is sent. A pause's At is derived from before
// (pausedAt), never sent.
func fromBody(b *api.FocusChangeBody, before Focus) Focus {
	f := Focus{NowMax: b.NowMax, LooseAt: b.LooseAt}
	if f.NowMax == 0 {
		f.NowMax = DefaultNowMax
	}
	if b.Release != nil {
		f.Release = &Release{Name: b.Release.Name, Date: b.Release.Date}
	}
	wasNow := map[string]bool{}
	for _, p := range before.Now {
		wasNow[p.Arc] = true
	}
	for _, p := range b.Now {
		at := p.AtLeast
		if at == 0 && !wasNow[p.Arc] {
			at = 1
		}
		f.Now = append(f.Now, Place{Arc: p.Arc, AtLeast: at, AtMost: p.AtMost})
	}
	for _, p := range b.Next {
		f.Next = append(f.Next, Place{Arc: p.Arc})
	}
	for _, p := range b.Paused {
		f.Paused = append(f.Paused, Pause{Arc: p.Arc, Except: slices.Clone(p.Except), At: pausedAt(before, p.Arc)})
	}
	return f
}

// level is a person's level of the arcs permission in the workspace: an
// admin's is edit (BAT-D40), anyone else's is membership.arcs.
func level(ctx context.Context, q store.Queryer, ws int64, a *core.Actor) (string, error) {
	var access, arcs string
	err := q.QueryRowContext(ctx, "SELECT access, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&access, &arcs)
	if store.IsNoRows(err) {
		return "", nil
	}
	if access == "admin" {
		return core.ArcsEdit, err
	}
	return arcs, err
}

// allowed says whether a caller reaches a level of the arcs permission:
// an agent's connection was checked for the operation's scope before the
// handler ran, so an agent reaches it; a person needs the level, edit
// covering propose.
func allowed(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, need string) (bool, error) {
	if a.Kind != core.KindHuman {
		return true, nil
	}
	have, err := level(ctx, q, ws, a)
	return have == core.ArcsEdit || have == need && need != "", err
}

// permissionRefusal is 403 arcs_permission_required, naming the level the
// call needs and the people who hold it.
func permissionRefusal(what, wsKey, handle, need string, who problem.WhoCan) *problem.Problem {
	words := map[string]string{core.ArcsEdit: "edit", core.ArcsPropose: "propose only"}
	p := problem.New(problem.CodeArcsPermissionRequired,
		fmt.Sprintf("%s in %s needs the arcs permission at %s; %s does not have it.", what, wsKey, words[need], handle), "").
		With("needed", need)
	p.WhoCan = &who
	return p
}

// held is the agents' live claims in the workspace, by the arc each
// counts under in f (claimedArc: Where's walk, the nearest arc the focus
// lists, "" for loose work; a claim on a listed arc itself, under that
// arc). A person's claims are shown, not counted (R227): they are kept
// apart in persons, and check walks them into people, since a person
// holding work under an arc a change pauses is told of it (R237).
type held struct {
	agents   map[string]int
	under    map[string]string   // the arc each claim counts under, by ticket key
	sessions map[string]string   // the session holding each claim, by ticket key
	planners map[string]bool     // the arcs an agent's claim on an arc counts under (R229)
	persons  []personClaim       // the persons' live claims, not walked
	people   map[string][]string // the persons holding claims under each arc, sorted (check's only)
}

// personClaim is a person's live claim: the ticket, the person, and
// whether it is planner work (a claim on an arc).
type personClaim struct {
	key, actor string
	planner    bool
}

// walkPeople sets h.people: by the arc each person's claim counts under in
// f, as an agent's would, the persons holding them, each once and sorted.
func (h *held) walkPeople(ctx context.Context, q store.Queryer, ws int64, f Focus) error {
	h.people = map[string][]string{}
	for _, c := range h.persons {
		arc, err := claimedArc(ctx, q, ws, f, c.key, c.planner)
		if err != nil {
			return err
		}
		if !slices.Contains(h.people[arc], c.actor) {
			h.people[arc] = append(h.people[arc], c.actor)
			slices.Sort(h.people[arc])
		}
	}
	return nil
}

// tellings is who a change tells to finish their step and hand off, by
// each arc it pauses: the agents' sessions (ChangedPayload's Told) and the
// persons (its ToldPeople).
type tellings struct {
	sessions, people map[string][]string
}

// count is holders_told: the holders told, one per session or person
// under each arc (R237), not one per claim.
func (t tellings) count() int {
	n := 0
	for _, s := range t.sessions {
		n += len(s)
	}
	for _, p := range t.people {
		n += len(p)
	}
	return n
}

// told is who a change from before to k.after tells to finish their step
// and hand off: by each arc it pauses, the sessions of the agents' claims
// counting under it and the persons holding claims under it, each once and
// sorted (R237). Work under a smaller arc the pause excepts counts under
// that arc, so its holders are not told; nor are an arc's when it was
// paused already.
func told(before Focus, k *checked) tellings {
	var out tellings
	if guardPause.Off() {
		return out
	}
	for _, p := range k.after.Paused {
		if s, _ := Where(before, p.Arc); s == SectionPaused {
			continue
		}
		var sessions []string
		for key, arc := range k.held.under {
			if s := k.held.sessions[key]; arc == p.Arc && !slices.Contains(sessions, s) {
				sessions = append(sessions, s)
			}
		}
		slices.Sort(sessions)
		if len(sessions) > 0 {
			if out.sessions == nil {
				out.sessions = map[string][]string{}
			}
			out.sessions[p.Arc] = sessions
		}
		if people := k.held.people[p.Arc]; len(people) > 0 {
			if out.people == nil {
				out.people = map[string][]string{}
			}
			out.people[p.Arc] = people
		}
	}
	return out
}

// closedArcStates is whether each of the arc workflow's states is closed:
// in the done or the closed category.
func closedArcStates(cfg *workflow.Config) map[string]bool {
	closed := map[string]bool{}
	for _, s := range cfg.ArcWorkflowOf().States {
		closed[s.Name] = s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed
	}
	return closed
}

// holding is focus.changed's Holds for a change from before to after: by
// each arc the change pauses, the open smaller arcs the pause holds, each
// walked up the workspace's arc tree to the first arc after lists, as
// HeldBy walks, landing on the paused arc. A smaller arc the pause excepts
// runs, and so do the arcs inside it; a closed arc is held by nothing.
// Each list is in ticket number order, at most MaxHolds. A change that
// pauses no arc reads no tree.
func holding(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, before, after Focus) (map[string][]string, error) {
	var pausing []string
	for _, p := range after.Paused {
		if s, _ := Where(before, p.Arc); s != SectionPaused {
			pausing = append(pausing, p.Arc)
		}
	}
	if len(pausing) == 0 {
		return nil, nil
	}
	walk := after
	walk.Version = before.Version + 1
	st := &arcState{ctx: ctx, q: q, ws: ws, f: walk, cfg: cfg}
	tree, err := st.arcs()
	if err != nil {
		return nil, err
	}
	closed := closedArcStates(cfg)
	var out map[string][]string
	for _, a := range tree.Arcs() {
		if _, state, _ := tree.Arc(a); closed[state] {
			continue
		}
		arc, err := st.listed(a)
		if err != nil {
			return nil, err
		}
		if arc == a || !slices.Contains(pausing, arc) || len(out[arc]) == MaxHolds {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[arc] = append(out[arc], a)
	}
	return out, nil
}

// taken is the places the agents' claims take: places count agents'
// claims only, a person's being shown, not counted (R227).
func (h held) taken() int {
	n := 0
	for _, k := range h.agents {
		n += k
	}
	return n
}

func claims(ctx context.Context, q store.Queryer, ws int64, now int64, f Focus, arcType string) (held, error) {
	h := held{agents: map[string]int{}, under: map[string]string{}, sessions: map[string]string{}, planners: map[string]bool{}}
	rows, err := q.QueryContext(ctx, `SELECT w.key, t.number, t.type, c.human, c.session_id, c.actor_id FROM claim c JOIN session s ON s.id = c.session_id
		JOIN ticket t ON t.id = c.ticket_id JOIN workspace w ON w.id = c.workspace_id
		WHERE c.workspace_id = ? AND `+ticket.LiveClaimCond+`
		ORDER BY t.number`, ws, now, now)
	if err != nil {
		return h, err
	}
	type claimed struct {
		key, session, actor string
		planner, human      bool
	}
	var list []claimed
	for rows.Next() {
		var (
			wsKey, typ, session, actor string
			number                     int64
			human                      bool
		)
		if err := rows.Scan(&wsKey, &number, &typ, &human, &session, &actor); err != nil {
			rows.Close()
			return h, err
		}
		list = append(list, claimed{wsKey + "-" + strconv.FormatInt(number, 10), session, actor, typ == arcType, human})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return h, err
	}
	for _, c := range list {
		if c.human {
			h.persons = append(h.persons, personClaim{c.key, c.actor, c.planner})
			continue
		}
		arc, err := claimedArc(ctx, q, ws, f, c.key, c.planner)
		if err != nil {
			return h, err
		}
		h.agents[arc]++
		h.under[c.key], h.sessions[c.key] = arc, c.session
		if c.planner {
			h.planners[arc] = true
		}
	}
	return h, nil
}

// claimedArc is the arc a claim on key counts under in f. Planner work, a
// claim on an arc the focus lists, is work on that arc and counts under
// it (R229); any other claim counts under listedArc's.
func claimedArc(ctx context.Context, q store.Queryer, ws int64, f Focus, key string, planner bool) (string, error) {
	if planner && Listed(f, key) {
		return key, nil
	}
	return listedArc(ctx, q, ws, f, key)
}

// listedArc is the arc a ticket sits under in f: its nearest arc, walked
// up to the first the focus lists (a smaller arc follows the arc it sits
// in), or "" for loose work and for an arc no listed arc is above.
func listedArc(ctx context.Context, q store.Queryer, ws int64, f Focus, key string) (string, error) {
	arc, err := ticket.NearestArc(ctx, q, ws, key)
	for steps := 0; err == nil && arc != "" && !Listed(f, arc) && steps < 100; steps++ {
		arc, err = ticket.NearestArc(ctx, q, ws, arc)
	}
	return arc, err
}

// get is focus.get: the focus as stored, the capacity read from config,
// and the agents under each arc.
func get(ctx context.Context, c *core.ReadCmd, _ *api.FocusGetIn) (*api.FocusGetOut, error) {
	var out *api.FocusGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		s, err := load(ctx, q, c.WS)
		if err != nil {
			return err
		}
		cfg, err := config(ctx, q, c.WS)
		if err != nil {
			return err
		}
		h, err := claims(ctx, q, c.WS, c.Now, s.f, cfg.ArcType())
		if err != nil {
			return err
		}
		out = getOut(c.WSKey, s, cfg.ClaimLimits().Workspace, h)
		if s.f.Version > 0 {
			if out.History, err = history(ctx, q, c.WS, c.WSKey, cfg); err != nil {
				return err
			}
			if err := pausedSince(ctx, q, c.WS, c.WSKey, out.Paused); err != nil {
				return err
			}
		}
		// What other writes caused in the stored focus, as warnings
		// (Carried; R255): one per paused arc with exceptions out of it
		// and one for the minimums (R259, B3-G7).
		arcs, err := refs(ctx, q, c.WS, c.WSKey, cfg, named(s.f))
		if err != nil {
			return err
		}
		f := s.f
		f.Capacity = out.Capacity
		problems, _ := Validate(f, arcs)
		_, carried := Carried(f, f, out.Capacity, problems, nil)
		out.Warnings = carried
		FitGet(out)
		return nil
	})
	return out, err
}

// getBudget is focus.get's size as sent: 8 KB.
const getBudget = 8 * 1024

// FitGet cuts focus.get to getBudget (R259, B3-G7), setting truncated: the
// warnings from the last, counted in warnings_more, then the history from
// the oldest. What is left, at 50 arcs and the write limits, fits (the
// golden sizes, TestArcGoldenSizes).
func FitGet(out *api.FocusGetOut) {
	size := func() int { return core.EncodedLen(out) }
	all := len(out.Warnings)
	core.Fit(size, getBudget, &out.Truncated, func() {
		core.KeepFitting(&out.Warnings, getBudget, func() int {
			out.WarningsMore = all - len(out.Warnings)
			return size()
		})
		out.WarningsMore = all - len(out.Warnings)
	}, func() {
		core.KeepFitting(&out.History, getBudget, size)
	})
}

func getOut(wsKey string, s *stored, capacity int, h held) *api.FocusGetOut {
	f := s.f
	out := &api.FocusGetOut{Workspace: wsKey, Version: f.Version, Capacity: capacity, NowMax: NowMaxOf(f), LooseAt: f.LooseAt,
		Now: []api.FocusNowRow{}, Next: []api.FocusPlace{}, Paused: []api.FocusPausedRow{}}
	if f.Version > 0 {
		out.ChangedAt, out.ChangedBy = s.updatedAt, s.updatedBy
	}
	if f.Release != nil {
		out.Release = &api.FocusRelease{Name: f.Release.Name, Date: f.Release.Date}
	}
	for _, p := range f.Now {
		out.Now = append(out.Now, api.FocusNowRow{Arc: p.Arc, AtLeast: p.AtLeast, AtMost: p.AtMost, Agents: h.agents[p.Arc]})
		if p.AtLeast > h.agents[p.Arc] {
			out.MinimumsWaiting += p.AtLeast - h.agents[p.Arc]
		}
	}
	for _, p := range f.Next {
		out.Next = append(out.Next, api.FocusPlace{Arc: p.Arc})
	}
	for _, p := range f.Paused {
		out.Paused = append(out.Paused, api.FocusPausedRow{Arc: p.Arc, Except: p.Except, At: p.At, Finishing: h.agents[p.Arc]})
	}
	if taken := h.taken(); capacity > taken {
		out.PlacesFree = capacity - taken
	}
	return out
}

// checked is a focus a body asks for, validated against the store: its
// problems, its warnings (Validate's, and capacity below the claims held
// now) and the claims under it.
type checked struct {
	after              Focus
	problems, warnings []problem.Violation
	held               held
	capacity           int
	cfg                *workflow.Config
}

func check(ctx context.Context, q store.Queryer, ws int64, wsKey string, now int64, b *api.FocusChangeBody, before Focus) (*checked, error) {
	cfg, err := config(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	k := &checked{after: fromBody(b, before), capacity: cfg.ClaimLimits().Workspace, cfg: cfg}
	k.after.Capacity = k.capacity
	arcs, err := refs(ctx, q, ws, wsKey, cfg, named(k.after))
	if err != nil {
		return nil, err
	}
	k.problems, k.warnings = Validate(k.after, arcs)
	k.problems, k.warnings = Carried(before, k.after, k.capacity, k.problems, k.warnings)
	k.after.Capacity = 0
	// The walks read the body's focus as set: Where takes a focus of
	// version 0 as none, every ticket loose work.
	walk := k.after
	walk.Version = before.Version + 1
	if k.held, err = claims(ctx, q, ws, now, walk, cfg.ArcType()); err != nil {
		return nil, err
	}
	if err := k.held.walkPeople(ctx, q, ws, walk); err != nil {
		return nil, err
	}
	if taken := k.held.taken(); k.capacity > 0 && taken > k.capacity {
		k.warnings = append(k.warnings, problem.Violation{Code: WarningCapacityBelowHeld, Field: "capacity",
			Detail: fmt.Sprintf("Agents hold %d claims in %s now, above its capacity of %d: nobody is stopped, and new claims wait until enough end.", taken, wsKey, k.capacity)})
	}
	if len(k.problems) > 0 || len(k.after.Now) == 0 {
		return k, nil
	}
	want := map[string]bool{}
	for _, p := range k.after.Now {
		want[p.Arc] = true
	}
	st := &arcState{ctx: ctx, q: q, ws: ws, f: walk, cfg: cfg}
	ready, err := st.readyArcs(want)
	if err != nil {
		return nil, err
	}
	for i, p := range k.after.Now {
		if !ready[p.Arc] && !arcs[p.Arc].Closed && !k.held.planners[p.Arc] {
			k.warnings = append(k.warnings, problem.Violation{Code: WarningNoReadyWork, Field: fmt.Sprintf("now[%d].arc", i),
				Detail: fmt.Sprintf("%s has no ready work: agents find nothing to take under it, and its at least keeps no place.", p.Arc)})
		}
	}
	return k, nil
}

// The warnings check adds to Validate's (arcs plan, section 2); they never
// refuse:
//   - capacity_below_held: the agents' claims held now are above the
//     capacity (a person's claim is shown, not counted, R227);
//   - arc_no_ready_work: an arc in Now has no ticket under it that an
//     agent could take now (ready or active, unheld, with no open wait),
//     so its at least keeps no place (ruling 7), and no planner's claim
//     counts under it (R229).
const (
	WarningCapacityBelowHeld = "capacity_below_held"
	WarningNoReadyWork       = "arc_no_ready_work"
)

func invalid(c problem.WhoCan, wsKey string, problems []problem.Violation) *problem.Problem {
	p := problem.New(problem.CodeFocusInvalid, fmt.Sprintf("The focus has %d %s.", len(problems), plural(len(problems), "problem", "problems")), "")
	p.Violations = problems
	p.WhoCan = &c
	p.FixCall = &problem.FixCall{Method: http.MethodGet, Path: "/v1/workspaces/" + wsKey + "/focus"}
	return p
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// validate is focus.validate: focus.change's checks, at the arcs
// permission's propose level, storing nothing.
func validate(ctx context.Context, c *core.ReadCmd, in *api.FocusValidateIn) (*api.FocusValidateOut, error) {
	var out *api.FocusValidateOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ok, err := allowed(ctx, q, c.WS, c.Actor, core.ArcsPropose)
		if err != nil {
			return err
		}
		if !ok {
			who := c.Engine().WhoCan(ctx, q, c.Actor, core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsPropose})
			return permissionRefusal("Checking a focus", c.WSKey, c.Actor.Handle, core.ArcsPropose, who)
		}
		s, err := load(ctx, q, c.WS)
		if err != nil {
			return err
		}
		k, err := check(ctx, q, c.WS, c.WSKey, c.Now, &in.Body, s.f)
		if err != nil {
			return err
		}
		out = &api.FocusValidateOut{Version: s.f.Version, Valid: len(k.problems) == 0, Violations: k.problems, Changes: []string{},
			Warnings: k.warnings}
		if out.Violations == nil {
			out.Violations = []problem.Violation{}
		}
		changes := Changes(s.f, k.after)
		if len(changes) > MaxListedChanges {
			out.ChangesCount = len(changes) - MaxListedChanges
			changes = changes[:MaxListedChanges]
		}
		out.Changes = append(out.Changes, changes...)
		out.Effects, err = effects(ctx, q, c.WS, c.Now, s.f, k)
		return err
	})
	return out, err
}

// effects are what a change would do: the holders told to finish their
// step (agents holding claims under an arc that leaves Now or Next for
// Paused), the tickets leaving and joining agents' ready lists, counted
// for a valid change only (readyMoves), and the places the arcs' at least
// keep and those no claim holds.
func effects(ctx context.Context, q store.Queryer, ws, now int64, before Focus, k *checked) (api.FocusEffects, error) {
	e := api.FocusEffects{HoldersTold: told(before, k).count()}
	for _, p := range k.after.Now {
		e.PlacesUsed += p.AtLeast
		if p.AtLeast > k.held.agents[p.Arc] {
			e.MinimumsWaiting += p.AtLeast - k.held.agents[p.Arc]
		}
	}
	if len(k.problems) == 0 {
		leaving, joining, err := readyMoves(ctx, q, ws, now, k.cfg, before, k.after)
		if err != nil {
			return e, err
		}
		e.LeavingReady, e.JoiningReady = &leaving, &joining
	}
	return e, nil
}

// readyMoves counts the tickets that would leave and join agents' ready
// lists when the focus before becomes after: the work an agent's
// ready_for=me may list, an unheld ticket in a ready or active state with
// no open wait, whose standing turns between offered to agents and held
// from every agent, as ReadyFilter judges it. A held ticket stays in its
// holder's list. Before any focus is set the filter holds nothing back.
func readyMoves(ctx context.Context, q store.Queryer, ws, now int64, cfg *workflow.Config, before, after Focus) (leaving, joining int, err error) {
	cond, args := ticket.InStates(cfg, workflow.CategoryReady, workflow.CategoryActive)
	if cond == "" {
		return 0, 0, nil
	}
	var wsKey string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&wsKey); err != nil {
		return 0, 0, err
	}
	rows, err := q.QueryContext(ctx, `SELECT t.number, t.type, COALESCE(t.parent_id, '') FROM ticket t WHERE t.workspace_id = ? AND `+cond+`
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
		AND NOT EXISTS (SELECT 1 FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id
			AND `+ticket.LiveClaimCond+`)`,
		append(append([]any{ws}, args...), now, now)...)
	if err != nil {
		return 0, 0, err
	}
	type work struct {
		key, parent string
		planner     bool
	}
	var list []work
	for rows.Next() {
		var n int64
		var typ, parent string
		if err := rows.Scan(&n, &typ, &parent); err != nil {
			rows.Close()
			return 0, 0, err
		}
		list = append(list, work{wsKey + "-" + strconv.FormatInt(n, 10), parent, typ == cfg.ArcType()})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	// The body's focus as set: Where takes a focus of version 0 as none.
	after.Version = before.Version + 1
	was := &arcState{ctx: ctx, q: q, ws: ws, f: before, cfg: cfg}
	will := &arcState{ctx: ctx, q: q, ws: ws, f: after, cfg: cfg}
	for _, t := range list {
		offered := true
		if before.Version > 0 {
			reason, _, _, err := was.standing(t.key, t.parent, t.planner)
			if err != nil {
				return 0, 0, err
			}
			offered = reason == ""
			will.tree = was.tree
		}
		reason, _, _, err := will.standing(t.key, t.parent, t.planner)
		if err != nil {
			return 0, 0, err
		}
		switch {
		case offered && reason != "":
			leaving++
		case !offered && reason == "":
			joining++
		}
	}
	return leaving, joining, nil
}

// focusRef is the focus's compact form in a version_conflict.
type focusRef struct {
	Workspace string `json:"workspace"`
	Version   int64  `json:"version"`
}

type target struct {
	s *stored
	k *checked
}

func changeHandler() core.Write[api.FocusChangeIn, target, api.FocusChangeOut] {
	return core.Write[api.FocusChangeIn, target, api.FocusChangeOut]{
		Load: func(c *core.Cmd, in *api.FocusChangeIn) (*target, error) {
			s, err := load(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ObjectFocus, c.WSKey)
			k, err := check(c.Ctx, c.Q, c.WS, c.WSKey, c.Now, &in.Body, s.f)
			if err != nil {
				return nil, err
			}
			return &target{s: s, k: k}, nil
		},
		Authorize: func(c *core.Cmd, _ *api.FocusChangeIn, _ *target) error {
			// A person changes or approves at edit. An agent's token
			// reached edit at stage 2a, and the proposal hook, after this,
			// lets only one at edit and approve approve (R218).
			if guardEditOnly.Off() {
				return nil
			}
			ok, err := allowed(c.Ctx, c.Q, c.WS, c.Actor, core.ArcsEdit)
			if err != nil || ok {
				return err
			}
			return c.Refuse(permissionRefusal("Changing the focus", c.WSKey, c.Actor.Handle, core.ArcsEdit,
				c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit})))
		},
		Version: func(c *core.Cmd, in *api.FocusChangeIn, t *target) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.s.f.Version, focusRef{Workspace: c.WSKey, Version: t.s.f.Version})
		},
		Rules: func(c *core.Cmd, _ *api.FocusChangeIn, t *target, v *core.Violations) {
			if len(t.k.problems) > 0 {
				v.Rest("focus.validate (POST /v1/workspaces/" + c.WSKey + "/focus/validate) lists every problem.")
				v.Add(invalid(c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit}), c.WSKey, t.k.problems))
			}
		},
		Apply: func(c *core.Cmd, in *api.FocusChangeIn, t *target) (*api.FocusChangeOut, error) {
			before, after := t.s.f, t.k.after
			out := &api.FocusChangeOut{Version: before.Version, Warnings: t.k.warnings}
			if len(Changes(before, after)) == 0 {
				out.Unchanged = true
				return out, nil
			}
			holds, err := holding(c.Ctx, c.Q, c.WS, t.k.cfg, before, after)
			if err != nil {
				return nil, err
			}
			if out.Version, out.EventSeq, err = write(c, nil, before, after, told(before, t.k), holds, "", "", ""); err != nil {
				return nil, err
			}
			return out, nil
		},
	}
}

// write stores after as the focus's next version over before, recording
// focus.changed in c's command: focus.change's, and an approval's or a
// reopen's place in ticket.transition's own (PlaceArc), with the holders
// told, by arc (ChangedPayload's Told and ToldPeople), and the smaller
// arcs each pause holds (its Holds, holding's). arc and place are the arc
// an approval or a reopen placed and its place, "" for focus.change's own
// (R255). A command approving a proposal names it in the row and the
// payload, as core stamps it on the command's events, so focus replay
// rebuilds the row's proposal. by is the version's actor: the system for
// a finished arc's leave (leave), else nil for c's own. notPlaced is the
// arc a reopen could not place in a full focus (notPlaced), whose version
// changes nothing.
func write(c *core.Cmd, by *core.Actor, before, after Focus, told tellings, holds map[string][]string, arc, place, notPlaced string) (version, seq int64, err error) {
	next := before.Version + 1
	proposal := ""
	if p := c.Proposal(); p != nil {
		proposal = p.Key
	}
	if by == nil {
		by = c.Actor
	}
	payload := Payload(next, before, after, proposal)
	payload.Told, payload.ToldPeople, payload.Holds = told.sessions, told.people, holds
	payload.Arc, payload.Place, payload.NotPlaced = arc, place, notPlaced
	seq, err = c.Emit(core.EventIn{Type: EventChanged, ObjectType: ObjectFocus, ObjectID: c.WSKey, VersionAfter: next,
		Payload: payload, Actor: by})
	if err != nil {
		return 0, 0, err
	}
	body := string(Encode(after))
	if before.Version == 0 {
		_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO focus (workspace_id, body, proposal, version, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, 1, ?, ?, ?, ?)`, c.WS, body, proposal, c.Now, by.ID, c.Now, by.ID)
	} else {
		var res sql.Result
		res, err = c.Q.ExecContext(c.Ctx, `UPDATE focus SET body = ?, proposal = ?, version = ?, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND version = ?`, body, proposal, next, c.Now, by.ID, c.WS, before.Version)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				err = fmt.Errorf("focus of %s: version %d moved under the lock", c.WSKey, before.Version)
			}
		}
	}
	if err != nil {
		return 0, 0, err
	}
	return next, seq, nil
}

package proposal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardProposalVersion = guard.Declare("proposal_version",
		"a proposal against an object that has moved since is not marked stale, so the approver reads it as applying")
	guardProposalDiff = guard.Declare("proposal_diff",
		"a proposed config change shows no diff against the config in force, only the whole new config")
)

// decoded is a stored proposal's operation decoded from its body, for its
// line, staleness and diff.
type decoded struct {
	agentAdd  *api.AgentCreateBody
	wsAdd     *api.WorkspaceCreateBody
	memberAdd *api.MemberAddBody
	memberUpd *api.MemberUpdateBody
	memberRm  *api.MemberRemoveBody
	connAdd   *api.ConnectionAddBody
	connUpd   *api.ConnectionUpdateBody
	connRev   *api.ConnectionRevokeBody
	config    *api.ConfigChangeBody
	template  *api.TemplateEditBody
	allow     *api.LintAllowAddBody
	item      *api.ItemUpdateBody
	focus     *api.FocusChangeBody
	move      *api.TicketTransitionBody
	save      *api.DocSaveBody
	arcs      *api.ArcsMoveBody
}

func decodeStored(op, body string) (*decoded, error) {
	d := &decoded{}
	var dst any
	switch op {
	case "agent.create":
		d.agentAdd = &api.AgentCreateBody{}
		dst = d.agentAdd
	case workspaceCreate:
		d.wsAdd = &api.WorkspaceCreateBody{}
		dst = d.wsAdd
	case "member.add":
		d.memberAdd = &api.MemberAddBody{}
		dst = d.memberAdd
	case "member.update":
		d.memberUpd = &api.MemberUpdateBody{}
		dst = d.memberUpd
	case "member.remove":
		d.memberRm = &api.MemberRemoveBody{}
		dst = d.memberRm
	case "connection.add":
		d.connAdd = &api.ConnectionAddBody{}
		dst = d.connAdd
	case "connection.update":
		d.connUpd = &api.ConnectionUpdateBody{}
		dst = d.connUpd
	case "connection.revoke":
		d.connRev = &api.ConnectionRevokeBody{}
		dst = d.connRev
	case "config.change":
		d.config = &api.ConfigChangeBody{}
		dst = d.config
	case "template.edit":
		d.template = &api.TemplateEditBody{}
		dst = d.template
	case "lint_allow.add":
		d.allow = &api.LintAllowAddBody{}
		dst = d.allow
	case "item.update":
		d.item = &api.ItemUpdateBody{}
		dst = d.item
	case focusChange:
		d.focus = &api.FocusChangeBody{}
		dst = d.focus
	case "ticket.transition":
		d.move = &api.TicketTransitionBody{}
		dst = d.move
	case arcsMove:
		d.arcs = &api.ArcsMoveBody{}
		dst = d.arcs
	case docSave:
		// A document's edit, as doc.propose stores it (R322).
		d.save = &api.DocSaveBody{}
		dst = d.save
	default:
		return nil, fmt.Errorf("proposal of %s, which is not proposable", op)
	}
	if err := json.Unmarshal([]byte(body), dst); err != nil {
		return nil, fmt.Errorf("proposal body of %s: %w", op, err)
	}
	return d, nil
}

// whatLine says in a line what approving the proposal does, naming its
// target as the server knows it.
func whatLine(ctx context.Context, q store.Queryer, r *row) (string, error) {
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return "", err
	}
	roles := func(list []string) string {
		if len(list) == 0 {
			return ""
		}
		return " as " + strings.Join(list, ", ")
	}
	switch {
	case d.agentAdd != nil:
		return fmt.Sprintf("Create the agent %s", d.agentAdd.Handle), nil
	case d.wsAdd != nil:
		line := fmt.Sprintf("Create the workspace %s, %s", d.wsAdd.Key, d.wsAdd.Name)
		j := d.wsAdd.Join
		if j == nil {
			return line, nil
		}
		// That it lets its proposer in, and with what, stands in the line
		// itself: a list, the CLI and a page that knows no join show only it.
		agent, err := handleOf(ctx, q, r.ProposedBy)
		return fmt.Sprintf("%s; %s joins it with %s%s", line, agent, strings.Join(j.Scopes, ", "), roles(j.Roles)), err
	case d.memberAdd != nil:
		return fmt.Sprintf("Add %s to %s with %s access%s", d.memberAdd.Handle, r.WSKey, d.memberAdd.Access, roles(d.memberAdd.Roles)), nil
	case d.memberUpd != nil:
		// What it gives, then what the member holds now (finding r-17), so
		// that the approver sees what changes.
		var parts, now []string
		var access, labels string
		err := q.QueryRowContext(ctx, `SELECT m.access, m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.handle = ?`, r.WS, r.Params["handle"]).Scan(&access, &labels)
		member := err == nil
		if err != nil && !store.IsNoRows(err) {
			return "", err
		}
		var held []string
		if member {
			if err := json.Unmarshal([]byte(labels), &held); err != nil {
				return "", fmt.Errorf("membership role_labels: %w", err)
			}
		}
		if d.memberUpd.Access != "" {
			parts = append(parts, d.memberUpd.Access+" access")
			if member {
				now = append(now, access+" access")
			}
		}
		if d.memberUpd.Roles != nil {
			parts = append(parts, rolesText(*d.memberUpd.Roles))
			if member {
				now = append(now, rolesText(held))
			}
		}
		if len(parts) == 0 {
			parts = append(parts, "nothing")
		}
		line := fmt.Sprintf("Give %s in %s %s", r.Params["handle"], r.WSKey, strings.Join(parts, " and "))
		if len(now) > 0 {
			line += "; now " + strings.Join(now, " and ")
		}
		return line, nil
	case d.memberRm != nil:
		return fmt.Sprintf("Remove %s from %s", r.Params["handle"], r.WSKey), nil
	case d.connAdd != nil:
		// The proposer collects the connection's enrolment code (ruling 7):
		// the line says so, since whoever holds the code acts as the agent
		// (ruling R82a).
		proposer, err := handleOf(ctx, q, r.ProposedBy)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Add connection %s for %s in %s with %s; %s collects its enrolment code", d.connAdd.HostLabel, r.Params["handle"],
			strings.Join(d.connAdd.Workspaces, ", "), strings.Join(d.connAdd.Scopes, ", "), proposer), nil
	case d.connUpd != nil, d.connRev != nil:
		name := r.Params["id"]
		m, err := connectionByID(ctx, q, r.Params["id"])
		if err != nil {
			return "", err
		}
		if m != nil {
			agent, err := handleOf(ctx, q, m.AgentID)
			if err != nil {
				return "", err
			}
			name = m.HostLabel + " (" + agent + ")"
		}
		if d.connUpd != nil {
			// Before and after (finding r-17).
			if m != nil {
				return fmt.Sprintf("Set connection %s's scopes from %s to %s", name, scopesText(m.Scopes), scopesText(d.connUpd.Scopes)), nil
			}
			return fmt.Sprintf("Set connection %s's scopes to %s", name, scopesText(d.connUpd.Scopes)), nil
		}
		return fmt.Sprintf("Revoke connection %s", name), nil
	case d.config != nil:
		return configLine(ctx, q, r)
	case d.template != nil:
		var latest int
		if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(number), 0) FROM template_version WHERE workspace_id = ? AND key = ?",
			r.WS, r.Params["key"]).Scan(&latest); err != nil {
			return "", err
		}
		line := fmt.Sprintf("Write version %d of template %s in %s", latest+1, r.Params["key"], r.WSKey)
		if d.template.Activate {
			line += ", and make it the active one"
		}
		return line, nil
	case d.allow != nil:
		return fmt.Sprintf("Let %s pass the lint rule %s in %s", quoteCut(d.allow.Pattern, 60), d.allow.Rule, r.WSKey), nil
	case d.item != nil:
		words, err := itemText(ctx, q, r.WS, r.WSKey, r.Params["key"], r.Params["id"])
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		return itemLine(r.Params["key"], r.Params["id"], words, d.item), nil
	case d.focus != nil:
		return focusLine(r.WSKey, d.focus), nil
	case d.move != nil:
		return moveLine(ctx, q, r.WS, r.WSKey, r.Params["key"], d.move.To, d.move.ExpectedVersion)
	case d.save != nil:
		return saveLine(ctx, q, r)
	case d.arcs != nil:
		return arcsLine(ctx, q, r.WS, d.arcs)
	}
	return r.Operation, nil
}

// ApprovedLine says in a line what approving proposal key of workspace ws
// did, for a's Finished row of a coordinator's approval: whatLine's words
// less what they read of the workspace as it stands, which the approval
// has changed (what a member holds now, a config's changes against the one
// in force, a template's next version, an item's words), and of arcs.move
// the moves it made. "" for a proposal that is gone, that a may not read,
// or whose stored body no longer decodes: the row then names its key alone.
func ApprovedLine(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, wsKey, key string) (string, error) {
	r, err := byKey(ctx, q, ws, wsKey, key)
	if err != nil || r == nil {
		return "", err
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return "", nil
	}
	if ok, err := reads(ctx, q, a, r); err != nil || !ok {
		return "", err
	}
	switch {
	case d.memberUpd != nil:
		var parts []string
		if d.memberUpd.Access != "" {
			parts = append(parts, d.memberUpd.Access+" access")
		}
		if d.memberUpd.Roles != nil {
			parts = append(parts, rolesText(*d.memberUpd.Roles))
		}
		return fmt.Sprintf("Give %s in %s %s", r.Params["handle"], r.WSKey, strings.Join(parts, " and ")), nil
	case d.connAdd != nil:
		return fmt.Sprintf("Add connection %s for %s in %s with %s", d.connAdd.HostLabel, r.Params["handle"],
			strings.Join(d.connAdd.Workspaces, ", "), strings.Join(d.connAdd.Scopes, ", ")), nil
	case d.connUpd != nil:
		name := r.Params["id"]
		if m, err := connectionByID(ctx, q, name); err != nil {
			return "", err
		} else if m != nil {
			agent, err := handleOf(ctx, q, m.AgentID)
			if err != nil {
				return "", err
			}
			name = m.HostLabel + " (" + agent + ")"
		}
		return fmt.Sprintf("Set connection %s's scopes to %s", name, scopesText(d.connUpd.Scopes)), nil
	case d.config != nil:
		return fmt.Sprintf("Change %s's config", r.WSKey), nil
	case d.template != nil:
		line := fmt.Sprintf("Write a version of template %s in %s", r.Params["key"], r.WSKey)
		if d.template.Activate {
			line += ", and make it the active one"
		}
		return line, nil
	case d.save != nil:
		doc := docOf(r)
		f, err := ticketAt(ctx, q, r.WS, r.WSKey, doc)
		if store.IsNoRows(err) {
			return "Change to the document " + doc, nil
		}
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Change to the document %s (%s)", quoteCut(f.Title, 80), doc), nil
	case d.item != nil && d.item.Fields != nil && d.item.Fields.Text != nil:
		// The item now has the words approved, so they don't name it.
		id := r.Params["id"]
		return strings.Replace(itemLine(r.Params["key"], id, "", d.item), " item "+id, " item", 1), nil
	case d.arcs != nil && r.Outcome != "":
		// The moves made: not one its approver left out, or one refused.
		var did []api.ArcMoveOutcome
		if err := json.Unmarshal([]byte(r.Outcome), &did); err != nil {
			return "", fmt.Errorf("proposal %s's outcome: %w", key, err)
		}
		d.arcs.Moves = slices.DeleteFunc(d.arcs.Moves, func(m api.ArcMove) bool {
			return !slices.ContainsFunc(did, func(o api.ArcMoveOutcome) bool { return o.Key == m.Key && o.Outcome == api.OutcomeMade })
		})
		return arcsLine(ctx, q, r.WS, d.arcs)
	}
	return whatLine(ctx, q, r)
}

// docOf is the key of the document a doc.save proposal edits, else "".
func docOf(r *row) string {
	if r.Operation != docSave {
		return ""
	}
	return r.Params["doc"]
}

// saveLine names the document a proposal edits, by its title cut to 80,
// then its key and the version it is at now: Change to the document
// "Guest checkout" (PA-40, now version 3). A document no longer read keeps
// its key.
func saveLine(ctx context.Context, q store.Queryer, r *row) (string, error) {
	doc := docOf(r)
	f, err := ticketAt(ctx, q, r.WS, r.WSKey, doc)
	if store.IsNoRows(err) {
		return "Change to the document " + doc, nil
	}
	if err != nil {
		return "", err
	}
	_, number, _ := core.SplitTicketKey(doc)
	var version int64
	err = q.QueryRowContext(ctx, `SELECT d.current_version FROM document d JOIN ticket t ON t.id = d.ticket_id AND t.workspace_id = d.workspace_id
		WHERE t.workspace_id = ? AND t.number = ?`, r.WS, number).Scan(&version)
	if err != nil && !store.IsNoRows(err) {
		return "", err
	}
	line := fmt.Sprintf("Change to the document %s (%s", quoteCut(f.Title, 80), doc)
	if version > 0 {
		line += fmt.Sprintf(", now version %d", version)
	}
	return line + ")", nil
}

// weightiest are the sections of a config that say who may do what, first
// in a line that names three.
var weightiest = []string{"workflow", "arc workflow", "grants", "provisioning grants", "limits"}

// configLine names the settings a config change changes, the weightiest
// first, to three, then counts the rest: Change PA's config: workflow,
// limits, agent rules and 2 more. One that changes nothing from the config
// in force, as once it is approved, names none.
func configLine(ctx context.Context, q store.Queryer, r *row) (string, error) {
	diff, err := configDiff(ctx, q, r)
	if err != nil {
		return "", err
	}
	var names []string
	for _, c := range diff {
		name := c.Path
		if i := strings.IndexAny(name, ".["); i >= 0 {
			name = name[:i]
		}
		if name = strings.ReplaceAll(name, "_", " "); name != "" && !contains(names, name) {
			names = append(names, name)
		}
	}
	weight := func(name string) int {
		if i := slices.Index(weightiest, name); i >= 0 {
			return i
		}
		return len(weightiest)
	}
	slices.SortStableFunc(names, func(a, b string) int { return weight(a) - weight(b) })
	line := fmt.Sprintf("Change %s's config", r.WSKey)
	if len(names) > 3 {
		return fmt.Sprintf("%s: %s and %d more", line, strings.Join(names[:3], ", "), len(names)-3), nil
	}
	if len(names) > 0 {
		line += ": " + strings.Join(names, ", ")
	}
	return line, nil
}

// focusLine says what a focus proposal sets: Now's arcs by rank, Next's
// in order and the paused ones, each named to five, then counted.
func focusLine(wsKey string, b *api.FocusChangeBody) string {
	named := func(keys []string) string {
		if len(keys) == 0 {
			return "none"
		}
		if len(keys) <= 5 {
			return strings.Join(keys, ", ")
		}
		return fmt.Sprintf("%s and %d more", strings.Join(keys[:5], ", "), len(keys)-5)
	}
	arcs := func(list []api.FocusPlace) string {
		keys := make([]string, len(list))
		for i, p := range list {
			keys[i] = p.Arc
		}
		return named(keys)
	}
	paused := make([]string, len(b.Paused))
	for i, p := range b.Paused {
		paused[i] = p.Arc
	}
	return fmt.Sprintf("Set %s's focus: Now %s; Next %s; paused %s", wsKey, arcs(b.Now), arcs(b.Next), named(paused))
}

func rolesText(roles []string) string {
	if len(roles) == 0 {
		return "no roles"
	}
	return "roles " + strings.Join(roles, ", ")
}

func scopesText(scopes []string) string {
	if len(scopes) == 0 {
		return "none"
	}
	return strings.Join(scopes, ", ")
}

// stale reports whether the object the proposal changes has moved since
// it was proposed, so that approving it applies nothing: its
// expected_version is no longer the object's version.
func stale(ctx context.Context, q store.Queryer, r *row) (bool, error) {
	if guardProposalVersion.Off() {
		return false, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return false, err
	}
	var expected *int64
	var current int64
	switch {
	case d.config != nil:
		expected = d.config.ExpectedVersion
		err = q.QueryRowContext(ctx, "SELECT config_version FROM workspace WHERE id = ?", r.WS).Scan(&current)
	case d.memberUpd != nil, d.memberRm != nil:
		if d.memberUpd != nil {
			expected = d.memberUpd.ExpectedVersion
		} else {
			expected = d.memberRm.ExpectedVersion
		}
		err = q.QueryRowContext(ctx, `SELECT m.version FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.handle = ?`, r.WS, r.Params["handle"]).Scan(&current)
	case d.connUpd != nil:
		expected = d.connUpd.ExpectedVersion
		err = q.QueryRowContext(ctx, "SELECT version FROM connection WHERE id = ?", r.Params["id"]).Scan(&current)
	case d.item != nil:
		expected = d.item.ExpectedVersion
		current, err = itemVersion(ctx, q, r.WS, r.WSKey, r.Params["key"], r.Params["id"])
	case d.arcs != nil:
		return arcsStale(ctx, q, r.WS, r.WSKey, d.arcs)
	case d.focus != nil:
		// A workspace with no focus yet is at version 0.
		expected = d.focus.ExpectedVersion
		err = q.QueryRowContext(ctx, "SELECT version FROM focus WHERE workspace_id = ?", r.WS).Scan(&current)
		if store.IsNoRows(err) {
			err = nil
		}
	case d.move != nil:
		expected = d.move.ExpectedVersion
		var f ticketFacts
		f, err = ticketAt(ctx, q, r.WS, r.WSKey, r.Params["key"])
		current = f.Version
	case d.template != nil:
		// A template edited, activated or retired since the proposal was
		// made: the proposed version no longer follows the active one it
		// was written against.
		var n int
		err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM event e JOIN template t ON t.workspace_id = e.workspace_id AND t.id = e.object_id
			WHERE e.workspace_id = ? AND e.object_type = 'template' AND t.key = ? AND e.seq > ?`, r.WS, r.Params["key"], r.CreatedSeq).Scan(&n)
		return n > 0, err
	default:
		return false, nil
	}
	if store.IsNoRows(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return expected == nil || *expected != current, nil
}

// configDiff lists a proposed config's changes against the config in
// force, path by path, in path order.
func configDiff(ctx context.Context, q store.Queryer, r *row) ([]api.ConfigDiff, error) {
	if r.State == StateApproved {
		return nil, nil // As configChanges: a later save's changes are not its own.
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil || d.config == nil {
		return nil, err
	}
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", r.WS).Scan(&raw); err != nil {
		return nil, err
	}
	var cur workflow.Config
	if err := json.Unmarshal([]byte(raw), &cur); err != nil {
		return nil, fmt.Errorf("workspace %s config: %w", r.WSKey, err)
	}
	before, err := generic(workflow.Normalise(cur))
	if err != nil {
		return nil, err
	}
	after, err := generic(workflow.Normalise(d.config.Config))
	if err != nil {
		return nil, err
	}
	if guardProposalDiff.Off() {
		return []api.ConfigDiff{{Path: "", After: after}}, nil
	}
	out := []api.ConfigDiff{}
	diffValues("", before, after, &out)
	return out, nil
}

// configChanges lists a proposed config's changes against the config in
// force as config.validate lists them, by state and move and never by
// position, before an answer fits them (BAT-298). None once it is approved:
// the config in force is then its own, or a later one, which it did not
// change.
func configChanges(ctx context.Context, q store.Queryer, r *row) ([]workflow.Change, error) {
	if r.State == StateApproved {
		return nil, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil || d.config == nil {
		return nil, err
	}
	cur, err := configInForce(ctx, q, r.WS, r.WSKey)
	if err != nil {
		return nil, err
	}
	return workflow.Diff(workflow.Normalise(cur), workflow.Normalise(d.config.Config)), nil
}

// generic is v as canonical JSON decodes: maps, lists, strings, numbers
// (json.Number), booleans and nulls.
func generic(v any) (any, error) {
	b, err := canon.Marshal(v)
	if err != nil {
		return nil, err
	}
	return bodyValue(string(b))
}

// diffValues appends each change between a and b under path: a key or
// list entry added, removed or changed. Objects are compared key by key,
// lists entry by entry.
func diffValues(path string, a, b any, out *[]api.ConfigDiff) {
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok && bok {
		keys := map[string]bool{}
		for k := range am {
			keys[k] = true
		}
		for k := range bm {
			keys[k] = true
		}
		list := make([]string, 0, len(keys))
		for k := range keys {
			list = append(list, k)
		}
		sort.Strings(list)
		for _, k := range list {
			p := k
			if path != "" {
				p = path + "." + k
			}
			av, ain := am[k]
			bv, bin := bm[k]
			switch {
			case !ain:
				*out = append(*out, api.ConfigDiff{Path: p, After: bv})
			case !bin:
				*out = append(*out, api.ConfigDiff{Path: p, Before: av})
			default:
				diffValues(p, av, bv, out)
			}
		}
		return
	}
	al, alok := a.([]any)
	bl, blok := b.([]any)
	if alok && blok {
		n := max(len(al), len(bl))
		for i := 0; i < n; i++ {
			p := path + "[" + strconv.Itoa(i) + "]"
			switch {
			case i >= len(al):
				*out = append(*out, api.ConfigDiff{Path: p, After: bl[i]})
			case i >= len(bl):
				*out = append(*out, api.ConfigDiff{Path: p, Before: al[i]})
			default:
				diffValues(p, al[i], bl[i], out)
			}
		}
		return
	}
	if string(canon.MustMarshal(a)) != string(canon.MustMarshal(b)) {
		*out = append(*out, api.ConfigDiff{Path: path, Before: a, After: b})
	}
}

var guardProposerGone = guard.Declare("proposer_gone",
	"a pending proposal stays approvable after its proposer is disabled, leaves the workspace or loses its last connection that may propose it")

// proposerGone reports whether a proposal's proposer can no longer stand
// behind it (finding r-09): disabled, no longer a member of the proposal's
// workspace, or holding no live connection, unrevoked and unexpired, that
// lists the workspace and has the scope proposing it needs (proposerScope):
// propose, or for an operation of the approval table its row's, a level of
// the arcs permission for focus.change (R256) and write for doc.save. A
// person's focus
// change stands while their membership is at the arcs permission's
// propose only level or above, as proposal.create checked it (R259).
func proposerGone(ctx context.Context, q store.Queryer, r *row, now int64) (bool, error) {
	if guardProposerGone.Off() {
		return false, nil
	}
	var disabled sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT disabled_at FROM actor WHERE id = ?", r.ProposedBy).Scan(&disabled)
	switch {
	case store.IsNoRows(err):
		return true, nil
	case err != nil:
		return false, err
	case disabled.Valid:
		return true, nil
	}
	if r.ProposedByKind == core.KindHuman && r.Operation == focusChange {
		var access, arcs string
		err := q.QueryRowContext(ctx, "SELECT access, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", r.WS, r.ProposedBy).
			Scan(&access, &arcs)
		if store.IsNoRows(err) {
			return true, nil
		}
		return err == nil && !proposesFocus(&core.Actor{Kind: core.KindHuman}, access, arcs), err
	}
	access, err := accessIn(ctx, q, r.WS, r.ProposedBy)
	if err != nil || access == "" {
		return err == nil, err
	}
	held, err := liveConnectionHolds(ctx, q, r.ProposedBy, r.WS, now, func(scopes []string) bool { return proposerScope(r.Operation, scopes) })
	return !held, err
}

// liveConnectionHolds reports whether agent holds a live connection, not
// revoked and unexpired at now, that lists workspace ws and whose scopes
// pass holds.
func liveConnectionHolds(ctx context.Context, q store.Queryer, agent string, ws, now int64, holds func([]string) bool) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT workspaces, scopes FROM connection WHERE agent_id = ? AND revoked_at IS NULL
		AND (expires_at IS NULL OR expires_at > ?)`, agent, now)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var spaces, scopes string
		if err := rows.Scan(&spaces, &scopes); err != nil {
			return false, err
		}
		var ids []int64
		var list []string
		if err := json.Unmarshal([]byte(spaces), &ids); err != nil {
			return false, fmt.Errorf("connection workspaces: %w", err)
		}
		if err := json.Unmarshal([]byte(scopes), &list); err != nil {
			return false, fmt.Errorf("connection scopes: %w", err)
		}
		if containsInt(ids, ws) && holds(list) {
			return true, rows.Err()
		}
	}
	return false, rows.Err()
}

// proposerScope reports whether a connection's scopes may propose op, as
// stage 2a reads them (api.ProposalCreateIn.InputScope): an operation of
// the approval table with its row's scope (focus.change at any level of
// the arcs permission, doc.save with write), the rest with propose.
func proposerScope(op string, scopes []string) bool {
	if r, ok := Rule(op); ok {
		return scopeHeld(scopes, r.ProposeScope)
	}
	return contains(scopes, registry.Propose.String())
}

// quoteCut quotes s, cut to n characters.
func quoteCut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return strconv.Quote(string(r[:n-1]) + "…")
	}
	return strconv.Quote(s)
}

var (
	mdCode = regexp.MustCompile("`([^`]+)`")
	mdMark = []*regexp.Regexp{
		regexp.MustCompile(`!?()\[([^\]]*)\]\([^()]*\)`),
		regexp.MustCompile(`(^|[^\w*])\*{1,3}([^\s*](?:[^*]*[^\s*])?)\*{1,3}`),
		regexp.MustCompile(`(^|[^\w])_{1,3}([^\s_](?:[^_]*[^\s_])?)_{1,3}\b`),
		regexp.MustCompile(`(^|[^~])~~([^~]+)~~`),
	}
)

// plainWords is a line of markdown as words: bold, italic, struck and code
// marks and a link's address left out, its spaces and line breaks one space
// each. Words in code keep their own marks.
func plainWords(s string) string {
	var out strings.Builder
	at := 0
	unmark := func(s string) string {
		for _, re := range mdMark {
			s = re.ReplaceAllString(s, "$1$2")
		}
		return s
	}
	for _, m := range mdCode.FindAllStringSubmatchIndex(s, -1) {
		out.WriteString(unmark(s[at:m[0]]))
		out.WriteString(s[m[2]:m[3]])
		at = m[1]
	}
	out.WriteString(unmark(s[at:]))
	return strings.Join(strings.Fields(out.String()), " ")
}

// itemLine says what an item.update proposal does (BAT-65): the item, by
// its words cut (by its id when the ticket holds it no longer), and its
// ticket, then each change.
func itemLine(key, id, words string, b *api.ItemUpdateBody) string {
	var parts []string
	switch b.State {
	case api.ItemDone:
		parts = append(parts, "tick it done")
	case api.ItemOpen:
		parts = append(parts, "reopen it")
	case "dropped":
		parts = append(parts, "drop it")
	}
	if f := b.Fields; f != nil {
		if f.Text != nil {
			parts = append(parts, "reword it to "+quoteCut(plainWords(*f.Text), 60))
		}
		if f.DoneWhen != nil {
			if *f.DoneWhen == "" {
				parts = append(parts, "clear what done means")
			} else {
				parts = append(parts, "say done means "+quoteCut(plainWords(*f.DoneWhen), 60))
			}
		}
		if f.Owner != nil {
			parts = append(parts, "give it to "+*f.Owner)
		}
		if f.Position > 0 {
			parts = append(parts, fmt.Sprintf("move it to place %d", f.Position))
		}
		if f.Evidence != nil || f.Confidence != "" {
			parts = append(parts, "change its evidence")
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "change nothing")
	}
	item := id
	if words != "" {
		item = quoteCut(plainWords(words), 40)
	}
	return fmt.Sprintf("On %s's item %s, %s", key, item, strings.Join(parts, ", "))
}

// itemText is the words of the item id on the ticket key, read as
// itemVersion reads its version; an item the workspace does not hold is
// no rows.
func itemText(ctx context.Context, q store.Queryer, ws int64, wsKey, key, id string) (string, error) {
	var s string
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok || prefix != wsKey {
		return "", sql.ErrNoRows
	}
	err := q.QueryRowContext(ctx, `SELECT i.text FROM item i JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
		WHERE i.workspace_id = ? AND i.id = ? AND t.number = ?`, ws, id, number).Scan(&s)
	return s, err
}

// itemVersion is the version of the item id on the ticket key in the
// workspace ws (key wsKey), read by SQL: the proposal package does not
// import the item package. An item the workspace does not hold is no
// rows.
func itemVersion(ctx context.Context, q store.Queryer, ws int64, wsKey, key, id string) (int64, error) {
	var v int64
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok || prefix != wsKey {
		return 0, sql.ErrNoRows
	}
	err := q.QueryRowContext(ctx, `SELECT i.version FROM item i JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
		WHERE i.workspace_id = ? AND i.id = ? AND t.number = ?`, ws, id, number).Scan(&v)
	return v, err
}

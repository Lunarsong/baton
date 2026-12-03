package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The config_invalid violation codes for an arcs section that would strand
// the arcs already filed (arcs plan, section 2's config.change row).
const (
	// ProblemArcTypeInUse: arc_type names a type other than the one filed
	// arcs have, which would leave them a type nothing reads.
	ProblemArcTypeInUse = "arc_type_in_use"
	// ProblemApproversInUse: the arc workflow changes the approvers of a
	// state arcs are in, which would leave them with an approval wait no
	// one owes, or none to approve.
	ProblemApproversInUse = "approvers_in_use"
)

var guardArcStateInUse = guard.Declare("arc_state_in_use",
	"config.change refuses an arc workflow that removes or closes a state arcs are in, or changes its approvers, and a new arc type's name while arcs have the old")

// arcTypeTaken is arc_type_taken for types that newly name the arc type
// a config reads while its arc_type is absent, arc (R279's A-F1(a)): its
// tickets would be filed as arcs. workflow.Validate checks an arc_type
// that is set; an absent one is checked here against the old config, so
// a config whose types already named its arc type keeps them, as the
// upgrade leaves a workspace whose tickets used it (R264's D1). The
// violation names the first free arc-2, arc-3 and so on, to set as
// arc_type.
func arcTypeTaken(ctx context.Context, q store.Queryer, ws int64, old, cfg workflow.Config) ([]problem.Violation, error) {
	at := cfg.ArcType()
	if cfg.ArcTypeName != "" || !slices.Contains(cfg.Types, at) || old.ArcType() == at && slices.Contains(old.Types, at) {
		return nil, nil
	}
	// The free name is one no stored ticket has either, as the design
	// type's is (R341).
	held, err := ticketTypes(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	free := ""
	for i := 2; free == ""; i++ {
		if n := fmt.Sprintf("%s-%d", at, i); !slices.Contains(cfg.Types, n) && !held[n] {
			free = n
		}
	}
	return []problem.Violation{{Code: workflow.ProblemArcTypeTaken, Field: "arc_type",
		Detail: fmt.Sprintf("types name %q, the arc type's name while arc_type is absent, so its tickets would be filed as arcs; set arc_type to a name none of types has, such as %q", at, free)}}, nil
}

// arcProblems is what the new config breaks for the arcs already filed. The
// arc workflow has no state map (the body's state_map is the ticket
// workflow's), so a state arcs are in is kept, open or closed as it was,
// with its approvers, until they leave it; and the arc type keeps its name
// while any ticket has it. A new name is arc_type_taken while any ticket
// has it, even one types no longer list, since that ticket would be filed
// as an arc (R341). The workflow's own rules (state_in_use,
// category_in_use, dead_end_in_use) are read on the two arc workflows and
// named under arc_workflow.
func arcProblems(ctx context.Context, q store.Queryer, ws int64, old, cfg workflow.Config) ([]problem.Violation, error) {
	if guardArcStateInUse.Off() {
		return nil, nil
	}
	arcType := old.ArcType()
	var out []problem.Violation
	if to := cfg.ArcType(); to != arcType && !slices.Contains(cfg.Types, to) && to != cfg.DesignType() {
		var held int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket WHERE workspace_id = ? AND type = ?", ws, to).Scan(&held); err != nil {
			return nil, err
		}
		if held > 0 {
			out = append(out, problem.Violation{Code: workflow.ProblemArcTypeTaken, Field: "arc_type",
				Detail: fmt.Sprintf("%d %s the type %q and would be filed as %s; set arc_type to a name no ticket has", held,
					plural(held, "ticket has", "tickets have"), to, plural(held, "an arc", "arcs"))})
		}
	}
	rows, err := q.QueryContext(ctx, "SELECT state, COUNT(*) FROM ticket WHERE workspace_id = ? AND type = ? GROUP BY state", ws, arcType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	arcs, total := map[string]int{}, 0
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, err
		}
		arcs[state] = n
		total += n
	}
	if err := rows.Err(); err != nil || total == 0 {
		return out, err
	}
	if cfg.ArcType() != arcType {
		out = append(out, problem.Violation{Code: ProblemArcTypeInUse, Field: "arc_type",
			Detail: fmt.Sprintf("%d %s the arc type %q, so it keeps its name while any ticket has it", total, plural(total, "ticket has", "tickets have"), arcType)})
	}
	from, to := old.ForType(arcType), cfg.ForType(cfg.ArcType())
	for _, v := range workflow.StateProblems(*from, *to, nil, arcs) {
		v.Field = "arc_" + v.Field
		if v.Code == workflow.ProblemStateInUse {
			name := strings.TrimPrefix(v.Field, "arc_workflow.states.")
			v.Detail = fmt.Sprintf("%q is removed while %d arcs are in it; the arc workflow has no state map, so keep it until they leave it", name, arcs[name])
		}
		out = append(out, v)
	}
	for _, s := range from.Workflow.States {
		if next, kept := to.StateByName(s.Name); kept && arcs[s.Name] > 0 && next.Approvers != s.Approvers {
			out = append(out, problem.Violation{Code: ProblemApproversInUse, Field: "arc_workflow.states." + s.Name + ".approvers",
				Detail: fmt.Sprintf("%q's approvers change from %q to %q while %d arcs are in it; change them once it is empty", s.Name, s.Approvers, next.Approvers, arcs[s.Name])})
		}
	}
	return out, nil
}

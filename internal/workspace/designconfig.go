package workspace

import (
	"context"
	"fmt"
	"slices"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The config_invalid violation codes for a design_type that would make
// tickets documents, or strand the documents already made (design-docs
// plan, section 3; R321).
const (
	// ProblemDesignTypeTaken: the design type's name is one of types or the
	// arc type's, so tickets of that type would be read as documents.
	ProblemDesignTypeTaken = "design_type_taken"
	// ProblemDesignTypeInUse: design_type names a type other than the one
	// the documents already made have, which would leave them tickets.
	ProblemDesignTypeInUse = "design_type_in_use"
)

var guardDesignTypeConfig = guard.Declare("design_type_config",
	"config.change refuses a design type that one of types or the arc type names, and a new design type's name while documents have the old")

// designTypeTaken is design_type_taken. The design type is a type of its
// own, never one of types or the arc type. A design_type that is set is
// checked as it stands. An absent one reads as design, and is checked
// against the old config, as arcTypeTaken does: types that newly name
// design are refused, while a config whose types already named it keeps
// them. The upgrade marks only a workspace with design tickets (R327), and
// design_type.upgrade sets that one's design_type at the first start; a
// workspace with none gets no upgrade, so its config keeps types naming
// design, and design_type absent, until a config change sets design_type.
// The violation names the first of design-2, design-3 and so on that
// none of types, the arc type and no stored ticket has, since a name a
// ticket has is designTypeInUse's design_type_taken (R341).
func designTypeTaken(ctx context.Context, q store.Queryer, ws int64, old, cfg workflow.Config) ([]problem.Violation, error) {
	if guardDesignTypeConfig.Off() {
		return nil, nil
	}
	d, arc := cfg.DesignType(), cfg.ArcType()
	inTypes := slices.Contains(cfg.Types, d)
	if cfg.DesignTypeName == "" && inTypes && old.DesignType() == d && slices.Contains(old.Types, d) {
		inTypes = false
	}
	if !inTypes && d != arc {
		return nil, nil
	}
	held, err := ticketTypes(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	free := ""
	for i := 2; free == ""; i++ {
		if n := fmt.Sprintf("%s-%d", d, i); !slices.Contains(cfg.Types, n) && n != arc && !held[n] {
			free = n
		}
	}
	whose := "one of types"
	if d == arc {
		whose = "the arc type's"
	}
	return []problem.Violation{{Code: ProblemDesignTypeTaken, Field: "design_type",
		Detail: fmt.Sprintf("the design type's name %q is %s, so its tickets would be read as documents; set design_type to a name none of types and not the arc type has, such as %q", d, whose, free)}}, nil
}

// ticketTypes is the set of types the workspace's stored tickets have.
func ticketTypes(ctx context.Context, q store.Queryer, ws int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT type FROM ticket WHERE workspace_id = ?", ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		var typ string
		if err := rows.Scan(&typ); err != nil {
			return nil, err
		}
		held[typ] = true
	}
	return held, rows.Err()
}

// designTypeInUse is design_type_in_use: the design type keeps its name
// while any ticket has it, since a document is a ticket of the design type
// and would otherwise become a ticket of a type nothing reads. A new name
// is design_type_taken while any ticket has it, even one types no longer
// list, since that ticket would read as a document with no document row
// (R341); a name types or the arc type hold is designTypeTaken's.
func designTypeInUse(ctx context.Context, q store.Queryer, ws int64, old, cfg workflow.Config) ([]problem.Violation, error) {
	from, to := old.DesignType(), cfg.DesignType()
	if guardDesignTypeConfig.Off() || to == from {
		return nil, nil
	}
	var docs, held int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(CASE WHEN type = ? THEN 1 END), COUNT(CASE WHEN type = ? THEN 1 END)
		FROM ticket WHERE workspace_id = ? AND type IN (?, ?)`, from, to, ws, from, to).Scan(&docs, &held); err != nil {
		return nil, err
	}
	var out []problem.Violation
	if docs > 0 {
		out = append(out, problem.Violation{Code: ProblemDesignTypeInUse, Field: "design_type",
			Detail: fmt.Sprintf("%d %s the design type %q, so it keeps its name while any ticket has it", docs, plural(docs, "document has", "documents have"), from)})
	}
	if held > 0 && !slices.Contains(cfg.Types, to) && to != cfg.ArcType() {
		out = append(out, problem.Violation{Code: ProblemDesignTypeTaken, Field: "design_type",
			Detail: fmt.Sprintf("%d %s the type %q and would be read as %s; set design_type to a name no ticket has", held,
				plural(held, "ticket has", "tickets have"), to, plural(held, "a document", "documents"))})
	}
	return out, nil
}

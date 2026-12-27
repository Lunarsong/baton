package apitest

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"baton/internal/clock"
)

// designTypeDefault and designState are workflow.DesignTypeDefault and the
// design workflow's one state (workflow.DesignState), which apitest may
// not import.
const (
	designTypeDefault = "design"
	designState       = "document"
)

// DesignTicket makes a ticket of workspace ws's design type, titled title,
// created by the lead, and returns its key (design-docs plan, section 10;
// R322). ticket.create refuses the design type, and a document is made by
// doc.create, so the helper writes the ticket's rows directly, as
// InsertAttachment writes an attachment's: the ticket in the design
// workflow's one state, its summary, and the workspace's next number. No
// event records them, so the world's checks skip the ticket group, whose
// replay rebuilds every ticket from its events. Its texts have no folded
// copy: it is one of the tickets still to be filled, which Check leaves out.
func (w *World) DesignTicket(t testing.TB, ws, title string) string {
	t.Helper()
	ctx := context.Background()
	id := w.WS(ws)
	var raw string
	if err := w.store.R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", id).Scan(&raw); err != nil {
		t.Fatalf("apitest: workspace %s: %v", ws, err)
	}
	var cfg struct {
		DesignType string `json:"design_type"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("apitest: workspace %s's config: %v", ws, err)
	}
	typ := cfg.DesignType
	if typ == "" {
		typ = designTypeDefault
	}
	w.exec(ctx, "UPDATE workspace SET next_ticket_no = next_ticket_no + 1 WHERE id = ?", id)
	var next int64
	if err := w.store.R.QueryRowContext(ctx, "SELECT next_ticket_no FROM workspace WHERE id = ?", id).Scan(&next); err != nil {
		t.Fatalf("apitest: workspace %s: %v", ws, err)
	}
	ticketID, by, now := clock.NewID(clock.TicketPrefix), w.ActorID(LeadHandle), w.Clock.NowMs()
	w.exec(ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields,
		state_entered_at, updated_seq, state_entered_seq, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, '', '{}', ?, 0, 0, 1, ?, ?, ?, ?)`, ticketID, id, next-1, typ, title, designState, now, now, by, now, by)
	w.exec(ctx, `INSERT INTO summary (workspace_id, ticket_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, 1, ?, ?, ?, ?)`, id, ticketID, now, by, now, by)
	w.exec(ctx, "INSERT INTO search_fill (workspace_id, ticket_id) VALUES (?, ?)", id, ticketID)
	w.skip = append(w.skip, "ticket")
	return ws + "-" + strconv.FormatInt(next-1, 10)
}

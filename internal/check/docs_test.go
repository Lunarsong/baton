package check_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocOffBoard (design-docs plan, section 3; R316 A; guards
// doc_off_board and lists_leave_docs): lead files the ticket PA-1 and the
// document PA-2, both in ready, a state and a board column of Basic's
// workflow, and both assigned to lead. board.get and lead's ticket.list
// ready_for=me hold PA-1 and not the document, and doc_off_board passes
// them; it names the document on a board or ready list that shows it, and
// once a claim names it.
func TestDocOffBoard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var made api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow: wrong total", "idempotency_key": "PA:test:1",
			"summary": map[string]any{"goal": "Order totals follow the decided rule for discount codes with gift cards."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		bug := made.Ticket.Key
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		ws, by := w.WS(apitest.PA), w.ActorID(apitest.LeadHandle)
		for _, q := range []string{"UPDATE ticket SET state = 'ready' WHERE workspace_id = ?",
			"INSERT INTO ticket_assignee (workspace_id, ticket_id, actor_id) SELECT workspace_id, id, '" + by + "' FROM ticket WHERE workspace_id = ?"} {
			if _, err := w.Store().W.ExecContext(ctx, q, ws); err != nil {
				t.Fatal(err)
			}
		}
		keys := func(op string, p apitest.P) []string {
			var out []string
			if op == "board.get" {
				var b api.BoardGetOut
				lead.Call(op, p, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
				for _, col := range b.Columns {
					for _, c := range col.Cards {
						out = append(out, c.Key)
					}
				}
				return out
			}
			var l api.TicketListOut
			lead.Call(op, p, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			for _, r := range l.Tickets {
				out = append(out, r.Key)
			}
			return out
		}
		board := func(_ context.Context, ws string) ([]string, error) {
			return keys("board.get", apitest.P{"ws": ws}), nil
		}
		ready := func(_ context.Context, ws string) ([]string, error) {
			return keys("ticket.list", apitest.P{"ws": ws, "ready_for": "me"}), nil
		}
		for name, read := range map[string]check.Board{"board.get": board, "ready_for=me": ready} {
			if got, _ := read(ctx, apitest.PA); !slices.Contains(got, bug) || slices.Contains(got, doc) {
				t.Errorf("%s: %v, want %s and not the document %s", name, got, bug, doc)
			}
		}
		if err := check.Run(ctx, w.Store().R, []check.Check{check.DocOffBoard(board, ready)}); err != nil {
			t.Errorf("board.get and ready_for=me as built: %v", err)
		}
		shown := func(read check.Board) check.Board {
			return func(ctx context.Context, ws string) ([]string, error) {
				got, err := read(ctx, ws)
				return append(got, doc), err
			}
		}
		for _, c := range []struct {
			board, ready check.Board
			want         string
		}{{shown(board), ready, " is among PA's board.get cards"}, {board, shown(ready), " is among PA's ready list"}} {
			err := check.Run(ctx, w.Store().R, []check.Check{check.DocOffBoard(c.board, c.ready)})
			if err == nil || !strings.Contains(err.Error(), doc+", a document,"+c.want) {
				t.Errorf("a list showing %s: %v, want it named: %q", doc, err, c.want)
			}
		}
		if _, err := w.Store().W.ExecContext(ctx, fmt.Sprintf(`INSERT INTO claim (id, workspace_id, ticket_id, session_id, actor_id, acting_role, human,
			state, ttl_s, taken_at, renewed_at, expires_at, created_at, created_by, updated_at, updated_by)
			SELECT 'c_TEST', workspace_id, id, 's_test', '%s', 'lead', TRUE, 'ended', 60, 0, 0, 0, 0, '%s', 0, '%s' FROM ticket
			WHERE workspace_id = ? AND type = 'design'`, by, by, by), ws); err != nil {
			t.Fatal(err)
		}
		err := check.Run(ctx, w.Store().R, []check.Check{check.DocOffBoard(board, ready)})
		if err == nil || !strings.Contains(err.Error(), doc+", a document, is claimed") {
			t.Errorf("a claim on %s: %v, want it named", doc, err)
		}
	})
}

// TestDocChecks (design-docs plan, section 3): on documents lead made and
// saved, a rename kept and a restore copied, the app's checks pass.
// doc_refs_match alone fails on either direction by itself, each put back
// after: an index that lacks a name its text cites, and one that holds a
// name its text does not cite. Each corruption then fails its own check
// and no other doc check, one by one:
// a version past the current one (doc_versions_chain), a renamed section
// that took a new id (doc_section_ids), an index row the text does not
// cite (doc_refs_match), and a version its proposer approved
// (doc_approval_not_own).
func TestDocChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		lead := w.Lead()
		ws, by := w.WS(apitest.PA), w.ActorID(apitest.LeadHandle)
		db := w.Store().W
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.ExecContext(ctx, q, args...); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		create := func(n int, text string) (string, string) {
			t.Helper()
			var ack api.DocAck
			lead.Call("doc.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("checks-%d", n),
				"title": fmt.Sprintf("Design %d", n), "text": text}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
			var id string
			if err := db.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", ws,
				strings.TrimPrefix(ack.Doc, apitest.PA+"-")).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return ack.Doc, id
		}
		// version inserts version n of the document copied from its version
		// 1, with sections and text when given, a given text hashed as
		// saved, and makes it current.
		version := func(doc string, n int, text, sections, approver, proposal any) {
			t.Helper()
			var hash any
			if s, ok := text.(string); ok {
				sum := sha256.Sum256([]byte(s))
				hash = hex.EncodeToString(sum[:])
			}
			exec(`INSERT INTO document_version (id, workspace_id, ticket_id, number, text, sections, body_hash, saved_by, approved_by,
				proposal_id, created_seq, created_at, created_by, updated_at, updated_by)
				SELECT ?, workspace_id, ticket_id, ?, COALESCE(?, text), COALESCE(?, sections), COALESCE(?, body_hash), saved_by, ?, ?, created_seq,
				created_at, created_by, updated_at, updated_by FROM document_version WHERE ticket_id = ? AND number = 1`,
				fmt.Sprintf("dv_check_%s_%d", doc, n), n, text, sections, hash, approver, proposal, doc)
			exec("UPDATE document SET current_version = ? WHERE ticket_id = ?", n, doc)
		}
		// report is each failing check's finding, by the check's name.
		report := func() map[string]string {
			t.Helper()
			out := map[string]string{}
			for _, c := range w.App.Checks() {
				if c.Group != check.GroupDocs {
					continue
				}
				if err := c.Run(ctx, w.Store().R); err != nil {
					out[c.Name[strings.LastIndex(c.Name, "(")+1:len(c.Name)-1]] = err.Error()
				}
			}
			return out
		}
		failing := func() []string {
			t.Helper()
			return slices.Sorted(maps.Keys(report()))
		}

		// A rename keeps its section's id; a restore copies its version's.
		key, _ := create(1, "# Checkout flow\n\nThe guest basket keeps PA-1 in view.\n\n## Totals\n\nDiscounts first.\n")
		var ack api.DocAck
		lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": key}, map[string]any{"expected_version": 1,
			"text": "# Checkout layout\n\nThe guest basket keeps PA-1 in view.\n\n## Totals\n\nDiscounts first.\n", "note": "a rename"}).
			WantSuccess(t).JSON(t, &ack)
		lead.Call("doc.restore", apitest.P{"ws": apitest.PA, "doc": key}, map[string]any{"expected_version": 2, "of": 1}).
			WantSuccess(t)
		if got := failing(); len(got) != 0 {
			t.Fatalf("on documents as lead wrote them, the checks %v fail, want none", got)
		}

		_, refs := create(4, "# Links\n\nSee PA-1.\n")
		var section string
		var seen int64
		if err := db.QueryRowContext(ctx, "SELECT section_id, seen_seq FROM document_ref WHERE ticket_id = ? AND kind = 'ticket' AND name = 'PA-1'",
			refs).Scan(&section, &seen); err != nil {
			t.Fatal(err)
		}
		const add = "INSERT INTO document_ref (workspace_id, ticket_id, section_id, kind, name, seen_seq) VALUES (?, ?, ?, 'ticket', ?, ?)"
		const drop = "DELETE FROM document_ref WHERE ticket_id = ? AND kind = 'ticket' AND name = ?"
		alone := func(direction string, do, undo func()) {
			t.Helper()
			do()
			if got := failing(); !slices.Equal(got, []string{"doc_refs_match"}) {
				t.Fatalf("when %s the failing checks are %v, want [doc_refs_match]", direction, got)
			}
			undo()
			if got := failing(); len(got) != 0 {
				t.Fatalf("put back after %s, the checks %v fail, want none", direction, got)
			}
		}
		alone("the text cites a name the index lacks",
			func() { exec(drop, refs, "PA-1") }, func() { exec(add, ws, refs, section, "PA-1", seen) })
		alone("the index holds a name the text does not cite",
			func() { exec(add, ws, refs, section, "PA-2", seen) }, func() { exec(drop, refs, "PA-2") })
		// A saved text with a blank line before its heading is judged as
		// any is: only redaction's marker reads as redacted (R335, R341).
		_, blank := create(99, "\n# Blank line first\n\nSee PA-1.\n")
		var blankSection string
		var blankSeen int64
		if err := db.QueryRowContext(ctx, "SELECT section_id, seen_seq FROM document_ref WHERE ticket_id = ? AND kind = 'ticket' AND name = 'PA-1'",
			blank).Scan(&blankSection, &blankSeen); err != nil {
			t.Fatal(err)
		}
		alone("a text with a blank line before its heading cites a name the index lacks",
			func() { exec(drop, blank, "PA-1") }, func() { exec(add, ws, blank, blankSection, "PA-1", blankSeen) })
		// A redacted text is judged on its marker (R345): an index left
		// holding the names the redacted text cited fails, and one rebuilt
		// from the marker passes.
		_, red := create(98, "# Redacted\n\nSee PA-1.\n")
		alone("a redacted text's index holds a name the marker does not cite",
			func() {
				exec("UPDATE document_version SET text = 'redacted by lead, 9 Nov: a test' WHERE ticket_id = ? AND number = 1", red)
			}, func() { exec(drop, red, "PA-1") })

		// Each corruption changes its own check's finding and no other's,
		// even a check that an earlier corruption already trips.
		corrupt := func(name string, do func()) {
			t.Helper()
			was := report()
			do()
			now, changed := report(), []string{}
			for _, c := range slices.Sorted(maps.Keys(now)) {
				if now[c] != was[c] {
					changed = append(changed, c)
				}
			}
			if !slices.Equal(changed, []string{name}) {
				t.Fatalf("corrupting %s changed the findings of %v, want %s's alone: %v", name, changed, name, now)
			}
		}
		_, chain := create(2, "# Plain\n\nNo names here.\n")
		corrupt("doc_versions_chain", func() {
			version(chain, 3, nil, nil, nil, nil)
			exec("UPDATE document SET current_version = 1 WHERE ticket_id = ?", chain)
		})
		_, ids := create(3, "# Checkout flow\n\nNo names here, only words about the basket.\n")
		corrupt("doc_section_ids", func() {
			text := "# Checkout layout\n\nNo names here, only words about the basket.\n"
			version(ids, 2, text, fmt.Sprintf(`[{"id":"h2","heading":"Checkout layout","level":1,"start":0,"end":%d}]`, len(text)), nil, nil)
		})
		corrupt("doc_refs_match", func() {
			exec("UPDATE document_ref SET name = 'PA-9' WHERE ticket_id = ?", refs)
		})
		_, own := create(5, "# Plain\n\nNo names here.\n")
		corrupt("doc_approval_not_own", func() {
			exec(`INSERT INTO proposal (id, workspace_id, number, operation, body, body_hash, reason, state, expires_at, proposed_by,
				proposed_by_kind, created_seq, created_at, created_by, updated_at, updated_by)
				VALUES ('pr_check_own', ?, 999, 'doc.save', '{}', 'h', 'a check', 'approved', 0, ?, 'agent', 1, 0, ?, 0, ?)`, ws, by, by, by)
			version(own, 2, nil, nil, by, "pr_check_own")
		})

		// A document's comments with their mentions and resolution, its
		// asks and its agent are what its events rebuild (R345): each row
		// changed alone fails doc_rows_replay, and put back passes.
		w.Human("pat", apitest.Member, apitest.PA)
		w.Agent("plan-1", "box-l", "coordinator")
		pat, plan := w.ActorID("pat"), w.ActorID("plan-1")
		live, liveID := create(6, "# Plan\n\n## Payment\n\nCard first.\n")
		livePath := apitest.P{"ws": apitest.PA, "doc": live}
		var cm api.DocCommentOut
		lead.Call("doc.comment", livePath, map[string]any{"section": "h2", "body": "@pat card first?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &cm)
		lead.Call("doc.comment.resolve", apitest.P{"ws": apitest.PA, "doc": live, "id": cm.ID}, map[string]any{}).WantSuccess(t)
		var ask api.DocAskOut
		lead.Call("doc.ask", livePath, map[string]any{"idempotency_key": "checks-ask", "agent": "plan-1", "sections": []string{"h2"},
			"note": "Check the card step."}).WantStatus(t, http.StatusCreated).JSON(t, &ask)
		lead.Call("doc.agent.set", livePath, map[string]any{"agent": "plan-1"}).WantSuccess(t)
		var resolved int64
		if err := db.QueryRowContext(ctx, "SELECT resolved_seq FROM document_comment WHERE id = ?", cm.ID).Scan(&resolved); err != nil {
			t.Fatal(err)
		}
		if msg, ok := report()["doc_rows_replay"]; ok {
			t.Fatalf("on rows as written, doc_rows_replay fails: %s", msg)
		}
		replayed := func(what string, do, undo func()) {
			t.Helper()
			corrupt("doc_rows_replay", do)
			undo()
			if msg, ok := report()["doc_rows_replay"]; ok {
				t.Fatalf("put back after %s, doc_rows_replay fails: %s", what, msg)
			}
		}
		replayed("a comment's body", func() { exec("UPDATE document_comment SET body = 'Cash first?' WHERE id = ?", cm.ID) },
			func() { exec("UPDATE document_comment SET body = '@pat card first?' WHERE id = ?", cm.ID) })
		replayed("a mention", func() { exec("DELETE FROM document_comment_mention WHERE comment_id = ?", cm.ID) },
			func() {
				exec("INSERT INTO document_comment_mention (workspace_id, comment_id, actor_id) VALUES (?, ?, ?)", ws, cm.ID, pat)
			})
		replayed("a resolution", func() { exec("UPDATE document_comment SET resolved_seq = NULL WHERE id = ?", cm.ID) },
			func() { exec("UPDATE document_comment SET resolved_seq = ? WHERE id = ?", resolved, cm.ID) })
		replayed("an ask's agent", func() { exec("UPDATE document_ask SET agent_actor_id = ? WHERE id = ?", by, ask.ID) },
			func() { exec("UPDATE document_ask SET agent_actor_id = ? WHERE id = ?", plan, ask.ID) })
		replayed("a document's agent", func() { exec("UPDATE document SET agent_actor_id = NULL WHERE ticket_id = ?", liveID) },
			func() { exec("UPDATE document SET agent_actor_id = ? WHERE ticket_id = ?", plan, liveID) })
	})
}

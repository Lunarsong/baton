package ticket_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestTicketChecks: after creates, updates and transitions that set
// labels, assignees and fields, summary edits and an entry, replaying each
// workspace's events rebuilds every ticket row and summary; each kind of
// change made behind the events' back is reported.
func TestTicketChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		w.Human("dev-1", apitest.Member, apitest.PA)
		key := w.create(agent, apitest.PA, body{"labels": []any{"checkout"}, "assignees": []any{"impl-1"},
			"fields": body{"head_revision": "abc1234"}})
		w.update(agent, key, body{"title": "Gift card total", "labels": []any{"docs"}, "assignees": []any{"dev-1", "impl-1"},
			"fields": body{"head_revision": nil, "merged_revision": "1234567"}}).WantStatus(t, 200)
		w.walk(agent, key, "in-review")
		w.update(agent, key, body{"assignees": []any{}}).WantStatus(t, 200)
		w.appendEntry(agent, key, body{"type": "note", "body": "An entry raises updated_seq."})
		other := w.create(w.lead, apitest.PB, nil)
		w.move(w.lead, other, "wont-fix", enter("wont-fix"))
		w.move(w.lead, other, "ready", body{"reason": "Reopened"})
		w.Check(t)

		ctx := context.Background()
		db := w.Store()
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.W.ExecContext(ctx, q, args...); err != nil {
				t.Fatalf("%v\n%s", err, q)
			}
		}
		ws := w.WS(apitest.PA)
		var id string
		if err := db.R.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = 1", ws).Scan(&id); err != nil {
			t.Fatal(err)
		}
		dev := w.ActorID("dev-1")
		cases := []struct {
			name, tamper, restore, want string
		}{
			{"title", "UPDATE ticket SET title = 'Edited behind the events' WHERE id = ?", "UPDATE ticket SET title = 'Gift card total' WHERE id = ?", "title is"},
			{"state", "UPDATE ticket SET state = 'done' WHERE id = ?", "UPDATE ticket SET state = 'in-review' WHERE id = ?", "state is"},
			{"version", "UPDATE ticket SET version = version + 1 WHERE id = ?", "UPDATE ticket SET version = version - 1 WHERE id = ?", "version is"},
			{"fields", "UPDATE ticket SET fields = '{}' WHERE id = ?", "", "fields are"},
			{"label", "DELETE FROM ticket_label WHERE ticket_id = ?", "INSERT INTO ticket_label (workspace_id, ticket_id, label) VALUES (" + strconv.FormatInt(ws, 10) + ", ?, 'docs')", "labels is"},
			{"assignee", "INSERT INTO ticket_assignee (workspace_id, ticket_id, actor_id) VALUES (" + strconv.FormatInt(ws, 10) + ", ?, '" + dev + "')",
				"DELETE FROM ticket_assignee WHERE ticket_id = ?", "assignees is"},
			// Slice 2a: the summary, the entry-driven updated_seq and the
			// state's entering event.
			{"goal", "UPDATE summary SET goal = 'Edited behind the events' WHERE ticket_id = ?", "", "goal is"},
			{"summary version", "UPDATE summary SET version = version + 1 WHERE ticket_id = ?", "UPDATE summary SET version = version - 1 WHERE ticket_id = ?", "version is"},
			{"updated_seq", "UPDATE ticket SET updated_seq = updated_seq - 1 WHERE id = ?", "UPDATE ticket SET updated_seq = updated_seq + 1 WHERE id = ?", "updated_seq is"},
			{"state_entered_seq", "UPDATE ticket SET state_entered_seq = 0 WHERE id = ?", "", "state_entered_seq is"},
		}
		var fields, goal string
		var entered int64
		if err := db.R.QueryRowContext(ctx, "SELECT fields, state_entered_seq FROM ticket WHERE id = ?", id).Scan(&fields, &entered); err != nil {
			t.Fatal(err)
		}
		if err := db.R.QueryRowContext(ctx, "SELECT goal FROM summary WHERE ticket_id = ?", id).Scan(&goal); err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			exec(c.tamper, id)
			err := check.Run(ctx, db.R, ticket.Checks())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s changed behind the events: the checks say %v; want %q", c.name, err, c.want)
			}
			switch {
			case c.restore != "":
				exec(c.restore, id)
			case c.name == "goal":
				exec("UPDATE summary SET goal = ? WHERE ticket_id = ?", goal, id)
			case c.name == "state_entered_seq":
				exec("UPDATE ticket SET state_entered_seq = ? WHERE id = ?", entered, id)
			default:
				exec("UPDATE ticket SET fields = ? WHERE id = ?", fields, id)
			}
			if err := check.Run(ctx, db.R, ticket.Checks()); err != nil {
				t.Fatalf("after restoring %s: %v", c.name, err)
			}
		}

		// A row no event created, and a ticket number counter behind the
		// tickets.
		exec(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields, state_entered_at, updated_seq,
			version, created_at, created_by, updated_at, updated_by)
			VALUES ('t_01M4JFNVGDQ0MFYTETDA1D2SNJ', ?, 99, 'task', 'No event', 'backlog', 'normal', '{}', 0, 0, 1, 0, 'x', 0, 'x')`, ws)
		err := check.Run(ctx, db.R, ticket.Checks())
		for _, want := range []string{"without exactly one ticket.created", "no events rebuild it", "next ticket number", "without exactly one summary"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("a ticket inserted behind the events: the checks say %v; want %q", err, want)
			}
		}
	})
}

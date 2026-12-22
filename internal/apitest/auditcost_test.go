package apitest

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/store"
	"baton/internal/testenv"
)

// statement is one read an audit made.
type statement struct {
	sql  string
	args []any
}

// recorder is a Queryer that keeps the statements read through it.
type recorder struct {
	store.Queryer
	read []statement
}

func (r *recorder) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.read = append(r.read, statement{query, args})
	return r.Queryer.QueryContext(ctx, query, args...)
}

func (r *recorder) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	r.read = append(r.read, statement{query, args})
	return r.Queryer.QueryRowContext(ctx, query, args...)
}

// auditStatements runs every check baton audit verify runs, the chains'
// included, on q, and returns what each read, by its name.
func auditStatements(t *testing.T, q store.Queryer) map[string][]statement {
	t.Helper()
	out := map[string][]statement{}
	for _, c := range app.AuditChecks() {
		r := &recorder{Queryer: q}
		_ = c.Run(context.Background(), r) // a made-up row need not hold
		out[c.Name] = r.read
	}
	return out
}

// auditedWorld is a world with a row of every kind the audit checks.
func auditedWorld(t *testing.T, engine store.Engine) *World {
	t.Helper()
	w := NewReal(t, engine)
	lead := w.Lead()
	keys := []string{}
	for _, title := range []string{"Receipt shows the gift card line", "Refunds round down"} {
		var tk api.TicketCreateOut
		lead.Call("ticket.create", P{"ws": PA}, map[string]any{"title": title}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		keys = append(keys, tk.Ticket.Key)
	}
	k := P{"key": keys[0]}
	lead.Call("item.add", k, map[string]any{"text": "The line has its amount", "done_when": "A receipt shows it."}).WantStatus(t, http.StatusCreated)
	lead.Call("entry.append", k, map[string]any{"type": "note", "body": "The total is right."}).WantStatus(t, http.StatusCreated)
	lead.Call("link.add", k, map[string]any{"kind": "relates-to", "target": keys[1]}).WantStatus(t, http.StatusCreated)
	lead.Call("wait.add", k, map[string]any{"kind": "ticket", "target": keys[1]}).WantStatus(t, http.StatusCreated)
	lead.Upload(keys[0], "build.log", []byte("build started\nok\n"), UploadForm{}).WantStatus(t, http.StatusCreated)
	lead.Call("decision.raise", P{"ws": PA}, map[string]any{"kind": "technical", "addressee": "role:owner", "question": "Which receipt does a guest get?",
		"options": []any{map[string]any{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
			map[string]any{"key": "B", "label": "Page", "explanation": "Shown on a page.", "trade_off": "Lost when closed"}},
		"recommendation": map[string]any{"option": "A", "reason": "Guests keep it."}}).WantStatus(t, http.StatusCreated)
	w.citingDocs(t, "first", 1)
	everyWriter(t, w)
	return w
}

// citingDocs creates n documents that cite an operation.
func (w *World) citingDocs(t *testing.T, tag string, n int) {
	t.Helper()
	for i := range n {
		w.Lead().Call("doc.create", P{"ws": PA}, map[string]any{"idempotency_key": fmt.Sprintf("%s:%s:%d", PA, tag, i),
			"title": fmt.Sprintf("Guest checkout %s %d", tag, i), "text": "# Guest checkout\n\n## Flow\n\nReads `ticket.create`.\n"}).
			WantStatus(t, http.StatusCreated)
	}
}

// forged writes made-up rows in a transaction that is never committed, for
// a check to judge.
type forged struct {
	*store.Tx
	t *testing.T
	// ws is PA's id, ticket and wait one of its tickets and that ticket's
	// wait; at and by are the time and actor of the events forged.
	ws           int64
	at           int64
	by           string
	ticket, wait string
}

func (w *World) forge(t *testing.T, fn func(f *forged)) {
	t.Helper()
	tx, err := w.Store().W.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	f := &forged{Tx: tx, t: t, ws: w.WS(PA), at: 1 << 42, by: "a_forger"}
	f.wait = f.one("SELECT id FROM wait")
	f.ticket = f.one("SELECT ticket_id FROM wait")
	fn(f)
}

func (f *forged) one(query string, args ...any) string {
	f.t.Helper()
	var v string
	if err := f.QueryRowContext(context.Background(), query, args...).Scan(&v); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return v
}

func (f *forged) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.ExecContext(context.Background(), query, args...); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

// event appends an event to stream ws and returns its sequence number. Its
// hashes chain nothing: no chain is verified over it.
func (f *forged) event(ws int64, typ, object, payload string) int64 {
	f.t.Helper()
	seq, err := strconv.ParseInt(f.one("SELECT CAST(COALESCE(MAX(seq), 0) + 1 AS TEXT) FROM event WHERE workspace_id = ?", ws), 10, 64)
	if err != nil {
		f.t.Fatal(err)
	}
	kind, _, _ := strings.Cut(typ, ".")
	if err := store.InsertEvent(context.Background(), f, &store.Event{WS: ws, Seq: seq, At: f.at, Actor: `{"id":"` + f.by + `"}`, ActorID: f.by,
		ActorKind: "agent", Type: typ, ObjectType: kind, ObjectID: object, VersionAfter: 1, TicketIDs: "[]", Payload: payload,
		PayloadHash: "-", PrevHash: "-", Hash: "-"}); err != nil {
		f.t.Fatal(err)
	}
	return seq
}

// approved adds an approved proposal, numbered n, whose approval's event is
// stream/seq, and returns its key and proposer.
func (f *forged) approved(n int, stream string, seq int64) (id, key, by string) {
	f.t.Helper()
	id, key = fmt.Sprintf("p_forged%d", n), fmt.Sprintf("%s-P%d", PA, n)
	by = f.one("SELECT proposed_by FROM proposal WHERE state = 'approved' ORDER BY number LIMIT 1")
	f.exec(`INSERT INTO proposal (id, workspace_id, number, operation, body, body_hash, reason, state, expires_at, proposed_by, proposed_by_kind,
		created_seq, result_seq, created_at, created_by, updated_at, updated_by)
		SELECT ?, workspace_id, ?, operation, body, body_hash, reason, state, expires_at, proposed_by, proposed_by_kind,
		created_seq, ?, created_at, created_by, updated_at, updated_by FROM proposal WHERE state = 'approved' ORDER BY number LIMIT 1`, id, n, seq)
	f.event(f.ws, "proposal.approved", id, fmt.Sprintf(`{"key":%q,"proposed_by":%q,"result_seq":%d,"result_stream":%q,"stamped":true}`, key, by, seq, stream))
	return id, key, by
}

// stamp is the payload of an event that names its proposal and proposer.
func stamp(key, by string) string { return fmt.Sprintf(`{"proposal":%q,"proposed_by":%q}`, key, by) }

// audit runs the check whose name contains name and returns what it found.
func (f *forged) audit(name string) string {
	f.t.Helper()
	for _, c := range app.AuditChecks() {
		if strings.Contains(c.Name, name) {
			if err := c.Run(context.Background(), f); err != nil {
				return err.Error()
			}
			return ""
		}
	}
	f.t.Fatalf("no check named %q", name)
	return ""
}

// wants fails unless the check named finds exactly want.
func (f *forged) wants(name, want string) {
	f.t.Helper()
	if got := f.audit(name); got != want {
		f.t.Errorf("%s: %q, want %q", name, got, want)
	}
}

// TestAuditStatementsStayFixed: what baton audit verify reads takes the
// same number of statements however many rows there are, over the same
// workspaces: four times the documents, and then five times the approvals,
// stamped events, approval waits, remaps and grants' uses, add none.
func TestAuditStatementsStayFixed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		same := func(what string, before, after map[string][]statement) {
			t.Helper()
			for name, read := range before {
				if len(read) == 0 || len(after[name]) != len(read) {
					t.Errorf("%s: %s took %d statements, and %d before", name, what, len(after[name]), len(read))
				}
			}
		}
		w := NewReal(t, engine)
		w.citingDocs(t, "first", 1)
		before := auditStatements(t, w.Store().R)
		w.citingDocs(t, "more", 3)
		same("four documents", before, auditStatements(t, w.Store().R))

		auditedWorld(t, engine).forge(t, func(f *forged) {
			n := 1000
			f.exec("UPDATE wait SET kind = 'approval', target = 'review' WHERE id = ?", f.wait)
			grow := func() {
				n++
				seq := f.event(f.ws, "ticket.updated", f.ticket, `{"next":true}`)
				_, key, by := f.approved(n, PA, seq+1)
				f.event(f.ws, "ticket.updated", f.ticket, stamp(key, by))
				f.event(f.ws, "ticket.transitioned", f.ticket, `{"to":"review"}`)
				f.event(f.ws, "wait.added", f.wait, `{}`)
				f.event(f.ws, "config.changed", "PA", `{"config_version":9}`)
				f.event(f.ws, "ticket.state_remapped", f.ticket, `{"key":"PA-1","config_version":9}`)
				f.event(store.InstanceStream, "grant.used", fmt.Sprintf("g_%d", n), `{"agent":"a_x","workspace":"PA","roles_added":["reviewer"]}`)
			}
			grow()
			before := auditStatements(t, f)
			for range 4 {
				grow()
			}
			same("five times the rows", before, auditStatements(t, f))
		})
	})
}

// TestAuditFindsEveryBreak: each check that reads its rows in one pass, or
// a row's own events by the object they name, finds each break, and says
// the same of it on both engines.
func TestAuditFindsEveryBreak(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := auditedWorld(t, engine)

		// Exactly one creating event: two, and then none.
		for _, c := range []struct{ check, table, created string }{
			{"an entry without exactly one entry.appended", "entry", "entry.appended"},
			{"an entry without exactly one entry.appended", "entry", "handoff.written"},
			{"an entry without exactly one entry.appended", "entry", "review.submitted"},
			{"a ticket without exactly one ticket.created", "ticket", "ticket.created"},
			{"an attachment without exactly one", "attachment", "attachment.uploaded"},
			{"an item without exactly one", "item", "item.added"},
			{"a link without exactly one", "link", "link.added"},
			{"a wait without exactly one", "wait", "wait.added"},
			{"a decision without exactly one", "decision", "decision.raised"},
			{"a decision without exactly one", "decision", "decision.recorded"},
			{"a proposal without exactly one", "proposal", "proposal.created"},
		} {
			w.forge(t, func(f *forged) {
				id := f.one("SELECT id FROM " + c.table + " ORDER BY id LIMIT 1")
				f.wants(c.check, "")
				f.event(f.ws, c.table+".noted", id, "{}")
				f.wants(c.check, "")
				f.event(f.ws, c.created, id, "{}")
				f.wants(c.check, "1 found")
			})
			w.forge(t, func(f *forged) {
				if c.table == "ticket" {
					f.exec(`INSERT INTO ticket (` + ticketColumns(f, "id, number") + `, id, number) SELECT ` + ticketColumns(f, "id, number") +
						`, 't_forged', 9999 FROM ticket ORDER BY number LIMIT 1`)
				} else {
					f.exec("UPDATE "+c.table+" SET id = 'x_forged' WHERE id = ?", f.one("SELECT id FROM "+c.table+" ORDER BY id LIMIT 1"))
				}
				f.wants(c.check, "1 found")
				f.event(f.ws, c.created, map[bool]string{true: "t_forged", false: "x_forged"}[c.table == "ticket"], "{}")
				f.wants(c.check, "")
			})
		}

		// SQLite keeps bytes in a column of text, where they equal no text:
		// a row no query finds, though it reads the same in Go.
		if engine == store.SQLite {
			for _, c := range []string{"event SET type", "event SET object_id", "workspace SET key"} {
				w.forge(t, func(f *forged) {
					const bytes = "stored as bytes"
					f.exec("DROP TRIGGER event_no_update")
					f.wants(bytes, "")
					table, column, _ := strings.Cut(c, " SET ")
					f.exec("UPDATE " + c + " = CAST(" + column + " AS BLOB) WHERE rowid = (SELECT MAX(rowid) FROM " + table + ")")
					f.wants(bytes, "1 found")
				})
			}
		}
		w.forge(t, func(f *forged) {
			const orphan = "a summary event naming no ticket"
			f.event(f.ws, "summary.updated", "sm_"+strings.TrimPrefix(f.ticket, "t_"), "{}")
			f.wants(orphan, "")
			f.event(f.ws, "summary.updated", "sm_nothing", "{}")
			f.event(f.ws, "summary.updated", "xx_"+strings.TrimPrefix(f.ticket, "t_"), "{}")
			f.wants(orphan, "2 found")
		})

		// An approval wait's command moved its ticket into the state.
		moved := func(f *forged) { f.event(f.ws, "ticket.transitioned", f.ticket, `{"to":"review"}`) }
		noise := func(f *forged, n int) {
			for range n {
				f.event(f.ws, "ticket.updated", f.ticket, "{}")
			}
		}
		for _, c := range []struct {
			what  string
			holds bool
			do    func(f *forged)
		}{
			{"moved into it", true, moved},
			{"created in it", true, func(f *forged) { f.event(f.ws, "ticket.created", f.ticket, `{"state":"review"}`); noise(f, 2) }},
			{"a config change", true, func(f *forged) { f.event(f.ws, "config.changed", "PA", "{}") }},
			{"moved 1000 events before", true, func(f *forged) { moved(f); noise(f, 999) }},
			{"moved 1001 events before", false, func(f *forged) { moved(f); noise(f, 1000) }},
			{"nothing before it", false, func(f *forged) {}},
			{"moved elsewhere", false, func(f *forged) { f.event(f.ws, "ticket.transitioned", f.ticket, `{"to":"done"}`) }},
			{"created elsewhere", false, func(f *forged) { f.event(f.ws, "ticket.created", f.ticket, `{"to":"review","state":"done"}`) }},
			{"another ticket moved", false, func(f *forged) { f.event(f.ws, "ticket.transitioned", "t_other", `{"to":"review"}`) }},
			{"moved at another time", false, func(f *forged) { moved(f); f.at++ }},
			{"moved by another actor", false, func(f *forged) { moved(f); f.by = "a_other" }},
			{"another actor between", false, func(f *forged) { moved(f); f.by = "a_other"; noise(f, 1); f.by = "a_forger" }},
			{"moved in another stream", false, func(f *forged) { f.event(store.InstanceStream, "ticket.transitioned", f.ticket, `{"to":"review"}`) }},
		} {
			w.forge(t, func(f *forged) {
				f.exec("UPDATE wait SET kind = 'approval', target = 'review' WHERE id = ?", f.wait)
				f.wants("an approval wait.added outside", "") // the wait's own follows a config change
				c.do(f)
				seq := f.event(f.ws, "wait.added", f.wait, "{}")
				moved(f) // a move after it counts for nothing
				want := ""
				if !c.holds {
					want = fmt.Sprintf("1 found, such as seq %d in workspace %d", seq, f.ws)
				}
				if got := f.audit("an approval wait.added outside"); got != want {
					t.Errorf("%s: %q, want %q", c.what, got, want)
				}
			})
		}

		// Proposals and the events their approvals stamped.
		const approval, named = "an approved proposal whose proposal.approved", "an event naming a proposal that is not approved"
		w.forge(t, func(f *forged) {
			f.wants(approval, "")
			f.wants(named, "")
			seq := f.event(f.ws, "ticket.updated", f.ticket, stamp(PA+"-P900", f.one("SELECT proposed_by FROM proposal WHERE state = 'approved' ORDER BY number LIMIT 1")))
			_, key, by := f.approved(900, PA, seq)
			at := f.event(store.InstanceStream, "agent.updated", "a_x", stamp(PA+"-P901", by))
			f.approved(901, "instance", at)
			f.wants(approval, "")
			f.wants(named, "")

			f.approved(902, "NOPE", seq)
			f.approved(903, PA, 1<<40)
			f.approved(904, PA, seq)
			f.wants(approval, fmt.Sprintf("[p_forged902: its approval's stream NOPE: sql: no rows in result set"+
				" p_forged903: its approval's event PA/%d: sql: no rows in result set"+
				" p_forged904: its approval's event PA/%d names proposal %q and proposer %q, not PA-P904 and %q]", int64(1)<<40, seq, key, by, by))

			a := f.event(f.ws, "ticket.updated", f.ticket, stamp("PA-P990", by))
			b := f.event(f.ws, "ticket.updated", f.ticket, stamp("nonsense", by))
			c := f.event(f.ws, "ticket.updated", f.ticket, stamp(key, "a_other"))
			f.exec("UPDATE proposal SET state = 'declined' WHERE id = 'p_forged901'")
			f.wants(named, fmt.Sprintf("[event %d/%d names \"nonsense\", which is no proposal key"+
				" event 0/%d names PA-P901 by %q; it is declined, proposed by %q"+
				" event %d/%d names PA-P990, which does not exist"+
				" event %d/%d names %s by \"a_other\"; it is approved, proposed by %q]", f.ws, b, at, by, by, f.ws, a, f.ws, c, key, by))
		})

		// A remap follows its config.changed.
		w.forge(t, func(f *forged) {
			const remap = "a ticket.state_remapped that does not follow"
			first := f.event(store.InstanceStream, "ticket.state_remapped", "t_x", `{"key":"PA-1","config_version":50}`)
			changed := f.event(f.ws, "config.changed", "PA", `{"config_version":50}`)
			f.event(f.ws, "ticket.state_remapped", f.ticket, `{"key":"PA-1","config_version":50}`)
			version := f.event(f.ws, "ticket.state_remapped", f.ticket, `{"key":"PA-1","config_version":51}`)
			f.at++
			later := f.event(f.ws, "ticket.state_remapped", f.ticket, `{"key":"PA-2","config_version":50}`)
			f.at--
			f.by = "a_other"
			other := f.event(f.ws, "ticket.state_remapped", f.ticket, `{"key":"PA-3","config_version":50}`)
			line := "ticket.state_remapped at seq %d (%s, config_version %d) does not follow, in its command, the config.changed at seq %d (config_version 50)"
			f.wants(remap, strings.Join([]string{fmt.Sprintf("ticket.state_remapped at seq %d (PA-1) follows no config.changed", first),
				fmt.Sprintf(line, version, "PA-1", 51, changed), fmt.Sprintf(line, later, "PA-2", 50, changed),
				fmt.Sprintf(line, other, "PA-3", 50, changed)}, "\n"))
		})

		// A grant's use that added roles has its member.updated.
		w.forge(t, func(f *forged) {
			const roles = "roles a grant's use added"
			use := func(grant, agent, workspace string) {
				f.event(store.InstanceStream, "grant.used", grant, fmt.Sprintf(`{"agent":%q,"workspace":%q,"roles_added":["reviewer","owner"]}`, agent, workspace))
			}
			update := func(ws int64, agent, grant, list string) {
				f.event(ws, "member.updated", agent, fmt.Sprintf(`{"grant":%q,"roles":[%s]}`, grant, list))
			}
			f.wants(roles, "")
			use("g_1", "a_1", "PA")
			update(f.ws, "a_1", "g_1", `"owner"`)
			update(f.ws, "a_1", "g_1", `"owner","reviewer","planner"`)
			f.wants(roles, "")
			use("g_2", "a_2", "PA")
			update(f.ws, "a_2", "g_other", `"owner","reviewer"`)
			use("g_3", "a_3", "PA")
			update(f.ws, "a_3", "g_3", `"owner"`)
			use("g_4", "a_4", "PB")
			update(f.ws, "a_4", "g_4", `"owner","reviewer"`)
			use("g_5", "a_5", "PA")
			update(f.ws, "a_other", "g_5", `"owner","reviewer"`)
			var want []string
			for i, ws := range []string{"PA", "PA", "PB", "PA"} {
				want = append(want, fmt.Sprintf("grant g_%d added [reviewer owner] to a_%d in %s with no member.updated naming it", i+2, i+2, ws))
			}
			f.wants(roles, "["+strings.Join(want, " ")+"]")
		})

		// An event's actor columns, whose check reads no payload.
		w.forge(t, func(f *forged) {
			const actor = "an event whose actor columns disagree"
			f.event(f.ws, "ticket.updated", f.ticket, "{}")
			f.wants(actor, fmt.Sprintf(`stream %d seq %s: actor_kind "agent", actor JSON ""`, f.ws, f.one("SELECT CAST(MAX(seq) AS TEXT) FROM event WHERE workspace_id = ?", f.ws)))
		})
		// An event no chain reads: past its stream's head, before the first,
		// or of a workspace that does not exist.
		outside := "an event its stream's chain does not hold"
		w.forge(t, func(f *forged) {
			f.wants(outside, "")
			head := f.one("SELECT CAST(event_seq AS TEXT) FROM workspace WHERE id = ?", f.ws)
			first := f.event(f.ws, "ticket.updated", f.ticket, "{}")
			f.event(f.ws, "ticket.updated", f.ticket, "{}")
			past := fmt.Sprintf("stream %d: 2 found past its head %s, the lowest seq %d", f.ws, head, first)
			f.wants(outside, past)
			head = f.one("SELECT CAST(event_seq AS TEXT) FROM instance")
			first = f.event(store.InstanceStream, "person.updated", f.by, "{}")
			past = fmt.Sprintf("stream 0: 1 found past its head %s, the lowest seq %d\n%s", head, first, past)
			f.wants(outside, past)
			f.exec("INSERT INTO event ("+store.EventColumns+") SELECT "+strings.NewReplacer("workspace_id", "9999", "seq", "7").Replace(store.EventColumns)+
				" FROM event WHERE workspace_id = ? AND seq = 1", f.ws)
			f.exec("INSERT INTO event (" + store.EventColumns + ") SELECT " + strings.Replace(store.EventColumns, "seq", "0", 1) +
				" FROM event WHERE workspace_id = 0 AND seq = 1")
			f.wants(outside, "stream 0: 1 found before its first or of no stream, the lowest seq 0\n"+past+
				"\nstream 9999: 1 found before its first or of no stream, the lowest seq 7")
		})
		// It reads every number an event holds, one that no chain covers too.
		if engine == store.SQLite {
			for _, column := range []string{"at", "version_after", "lint_ruleset_version", "redacted"} {
				w.forge(t, func(f *forged) {
					f.exec("DROP TRIGGER event_no_update")
					seq := f.event(f.ws, "ticket.updated", f.ticket, "{}")
					f.exec("UPDATE event SET actor_kind = '', "+column+" = 'x' WHERE workspace_id = ? AND seq = ?", f.ws, seq)
					if got := f.audit("an event whose actor columns disagree"); !strings.Contains(got, `name "`+column+`"`) {
						t.Errorf("%s holds text: %q", column, got)
					}
				})
			}
		}
	})
}

// ticketColumns lists the ticket table's columns but those named.
func ticketColumns(f *forged, but string) string {
	f.t.Helper()
	rows, err := f.QueryContext(context.Background(), "SELECT * FROM ticket WHERE number < 0")
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	all, err := rows.Columns()
	if err != nil {
		f.t.Fatal(err)
	}
	return strings.Join(slices.DeleteFunc(all, func(c string) bool { return slices.Contains(strings.Split(but, ", "), c) }), ", ")
}

// listRead matches a step of SQLite's plan that reads a whole table, or
// every row of a workspace or of one type in it. The two indexes left out
// hold one row for each workspace.
var (
	listRead = regexp.MustCompile(`^SCAN |\(workspace_id=\?( AND type=\?)?\)`)
	oneRow   = regexp.MustCompile(`sqlite_autoindex_(focus|attachment_ref_start)_1 `)
	// ofEachWorkspace is a list read for each workspace, which reads each
	// row once.
	ofEachWorkspace = regexp.MustCompile(`\(workspace_id=\?\)`)
)

// TestAuditReadsNoListForEachRow: no statement of baton audit verify reads a
// list, a whole table or every event of a type, again for each row of
// another. SQLite is never analyzed, so its plan is the same at any size,
// and a plan that does so takes minutes on a real log.
func TestAuditReadsNoListForEachRow(t *testing.T) {
	w := auditedWorld(t, store.SQLite)
	ctx := context.Background()
	seen := 0
	for name, read := range auditStatements(t, w.Store().R) {
		for _, s := range read {
			rows, err := w.Store().R.QueryContext(ctx, "EXPLAIN QUERY PLAN "+s.sql, s.args...)
			if err != nil {
				t.Fatalf("%s: %v\n%s", name, err, s.sql)
			}
			// Steps under one parent are nested loops, the first outermost;
			// a correlated subquery runs for each row of what is around it.
			inner, loops := map[int64]bool{}, map[int64]int{}
			outermost := ""
			for rows.Next() {
				var id, parent, unused int64
				var step string
				if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
					t.Fatal(err)
				}
				seen++
				inner[id] = inner[parent] || strings.HasPrefix(step, "CORRELATED")
				if !strings.HasPrefix(step, "SCAN ") && !strings.HasPrefix(step, "SEARCH ") {
					continue
				}
				if outermost == "" {
					outermost = step
				}
				workspaces := strings.HasPrefix(outermost+" ", "SCAN w ") && ofEachWorkspace.MatchString(step)
				if (inner[parent] || loops[parent] > 0) && listRead.MatchString(step) && !oneRow.MatchString(step) && !workspaces {
					t.Errorf("%s: for each row, %s\n%s", name, step, s.sql)
				}
				loops[parent]++
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			rows.Close()
		}
	}
	if seen < 100 {
		t.Errorf("only %d plan steps read", seen)
	}
}

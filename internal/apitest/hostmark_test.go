package apitest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// markTicket is a ticket the lead creates for host-mark tests.
func markTicket(t *testing.T, lead *apitest.Client, key string) string {
	t.Helper()
	var created api.TicketCreateOut
	lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:" + key, "title": "Clean the captures",
		"summary": map[string]any{"goal": "The captures folder is emptied before each run."}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
	return created.Ticket.Key
}

// note appends a note and returns the call's response.
func note(c *apitest.Client, ticket, key, body string) *apitest.Response {
	return c.Call("entry.append", apitest.P{"key": ticket}, map[string]any{"idempotency_key": "PA:" + key, "type": "note", "body": body})
}

// TestHostMarks is R209's host mark (BAT-29) end to end: an agent marks a
// path on its own host and a person on one of the workspace's; a marked
// home path is stored with its home variable and a path outside the home
// folder as written; the event records each mark and lint_mark.list lists
// them newest first; a mark on another host and a secret inside a mark are
// refused; and a refused path's fix offers the marked form, with the
// workspace's hosts for a person to choose, every path named.
func TestHostMarks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-2", "win-1", "implementer")
		w.Agent("impl-3", "mac-1", "implementer")
		key := markTicket(t, lead, "marks")

		var out api.EntryAppendOut
		note(impl, key, "marks:agent", `Please run [C:\Dev\tools\clean-captures.ps1](host:win-1) as an administrator.`).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if want := []api.HostMark{{Path: `C:\Dev\tools\clean-captures.ps1`, Host: "win-1", Rules: []string{"abs-path"}}}; !reflect.DeepEqual(out.Marks, want) {
			t.Errorf("the agent's reply marks %+v, want %+v", out.Marks, want)
		}
		note(lead, key, "marks:person", `Logs are in [/srv/app/logs](host:mac-1).`).WantStatus(t, http.StatusCreated)

		// A marked home path's account name is stored as its home variable.
		for i, c := range []struct {
			who                *apitest.Client
			body, stored, home string
		}{
			{impl, `Run [C:\Users\sam\Dev\tools\upload.ps1](host:win-1).`, `Run [%USERPROFILE%\Dev\tools\upload.ps1](host:win-1).`, lint.HomeWindows},
			{lead, `See [/Users/sam/proj/a.log](host:mac-1).`, `See [$HOME/proj/a.log](host:mac-1).`, lint.HomeUnix},
			{lead, `See [/home/sam/proj/b.log](host:mac-1).`, `See [$HOME/proj/b.log](host:mac-1).`, lint.HomeUnix},
		} {
			var o api.EntryAppendOut
			note(c.who, key, "marks:home:"+string(rune('a'+i)), c.body).WantStatus(t, http.StatusCreated).JSON(t, &o)
			if len(o.Marks) != 1 || o.Marks[0].Home != c.home || !reflect.DeepEqual(o.Marks[0].Rules, []string{"home-path", "user-name"}) {
				t.Errorf("%s: the reply marks %+v, want home %s and the rules it passed", c.body, o.Marks, c.home)
			}
			var got api.EntryGetOut
			lead.Call("entry.get", apitest.P{"key": key, "id": o.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if got.Entry.Body != c.stored {
				t.Errorf("%s is stored as %s, want %s", c.body, got.Entry.Body, c.stored)
			}
			var payload struct {
				Body  string
				Marks []api.HostMark
			}
			var raw string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?",
				w.WS(apitest.PA), o.EventSeq).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(raw), &payload); err != nil || payload.Body != c.stored || !reflect.DeepEqual(payload.Marks, o.Marks) {
				t.Errorf("%s: the event records %s, want the stored body and its marks", c.body, raw)
			}
		}

		// Another host is refused, naming the field; so is a path on it.
		p := note(lead, key, "marks:nope", `Run [scripts/clean.ps1](host:nas-9).`).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "body" || !strings.Contains(p.Detail, "host:nas-9") || !strings.Contains(p.Fix, "mac-1, win-1") {
			t.Errorf("a mark on another host: field %q, %q, %q", p.Field, p.Detail, p.Fix)
		}
		p = note(impl, key, "marks:nope:abs", `Run [C:\Dev\x.ps1](host:nas-9).`).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		if ms := hostMatches(p); len(ms) != 1 || !strings.Contains(ms[0].Rewrite, "host:win-1") {
			t.Errorf("a path marked on another host: %+v, want its fix to name the agent's own host", ms)
		}
		// A mark in a code span or code block is code to a reader, so no
		// mark: its host is not checked, it is not recorded, and a path in
		// it meets the path rules.
		var code api.EntryAppendOut
		note(lead, key, "marks:code", "Run `[scripts/clean.ps1](host:nas-9)` as typed.").WantStatus(t, http.StatusCreated).JSON(t, &code)
		if len(code.Marks) != 0 {
			t.Errorf("a mark in a code span is recorded: %+v", code.Marks)
		}
		p = note(impl, key, "marks:code:abs", "Run\n\n```\n[C:\\Dev\\x.ps1](host:win-1)\n```\n").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		if ms := hostMatches(p); len(ms) != 1 || ms[0].Rule != "abs-path" {
			t.Errorf("a path in a code block's mark: %+v, want abs-path", ms)
		}
		// A secret inside a mark is refused.
		jwt := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJpbXBsLTEifQ.Zk2LmQ4xR7tW1_9f8-Q2hlY2tvdXQ"
		p = note(impl, key, "marks:secret", `Run [C:\Dev\`+jwt+`](host:win-1).`).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		if ms := hostMatches(p); len(ms) != 1 || ms[0].Rule != "jwt" {
			t.Errorf("a token inside a mark: %+v, want jwt alone", ms)
		}

		// The owner's case: two home paths, one refusal naming both, with
		// the hosts a person chooses from.
		two := `Run C:\Users\sam\Dev\tools\clean-captures.ps1, then C:\Users\sam\Dev\tools\upload.ps1.`
		p = note(lead, key, "marks:two", two).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		ms := hostMatches(p)
		if len(ms) != 2 || p.Extra["omitted"] != nil {
			t.Fatalf("two home paths: %+v, omitted %v; want both listed", ms, p.Extra["omitted"])
		}
		for i, path := range []string{`C:\Users\sam\Dev\tools\clean-captures.ps1`, `C:\Users\sam\Dev\tools\upload.ps1`} {
			if !strings.Contains(ms[i].Rewrite, "["+path+"](host:LABEL)") || !strings.Contains(ms[i].Rewrite, `%USERPROFILE%\Dev\tools`) {
				t.Errorf("match %d's fix %q, want the marked form of %s and its portable form", i, ms[i].Rewrite, path)
			}
		}
		if hosts, _ := json.Marshal(p.Extra["hosts"]); string(hosts) != `["mac-1","win-1"]` {
			t.Errorf("the refusal lists hosts %s", hosts)
		}

		// lint_mark.list lists them newest first, a page at a time.
		var list api.LintMarkListOut
		lead.Call("lint_mark.list", apitest.P{"ws": apitest.PA, "limit": "4"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Marks) != 4 || list.NextCursor == "" || list.Marks[0].Marks[0].Path != "$HOME/proj/b.log" ||
			list.Marks[0].Ticket != key || list.Marks[0].Type != "note" || list.Marks[0].Written.By.Handle != apitest.LeadHandle || list.Marks[3].Marks[0].Host != "mac-1" {
			t.Fatalf("lint_mark.list's first page: %+v", list)
		}
		var rest api.LintMarkListOut
		lead.Call("lint_mark.list", apitest.P{"ws": apitest.PA, "cursor": list.NextCursor}, nil).WantStatus(t, http.StatusOK).JSON(t, &rest)
		if len(rest.Marks) != 1 || rest.NextCursor != "" || rest.Marks[0].Entry != out.Entry.ID || rest.Marks[0].Written.By.HostLabel != "win-1" {
			t.Errorf("lint_mark.list's last page: %+v", rest)
		}

		// A path with spaces is one path in a mark, its account name
		// stored as the home variable.
		var sp api.EntryAppendOut
		note(impl, key, "marks:spaces", `Open [C:\Users\sam\My Documents\x.txt](host:win-1).`).WantStatus(t, http.StatusCreated).JSON(t, &sp)
		var got api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": key, "id": sp.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Entry.Body != `Open [%USERPROFILE%\My Documents\x.txt](host:win-1).` || len(sp.Marks) != 1 || sp.Marks[0].Path != `%USERPROFILE%\My Documents\x.txt` {
			t.Errorf("a path with spaces is stored as %s, marks %+v", got.Entry.Body, sp.Marks)
		}
	})
}

// TestHostMarkExpired: a host mark names a live connection's host label;
// an expired or revoked connection's is refused (R209).
func TestHostMarkExpired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		old := w.Agent("impl-4", "win-old", "implementer")
		key := markTicket(t, lead, "expired")
		note(lead, key, "expired:live", `Run [scripts/clean.ps1](host:win-old).`).WantStatus(t, http.StatusCreated)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE connection SET expires_at = ? WHERE id = ?",
			w.Clock.NowMs()-1, old.ConnectionID); err != nil {
			t.Fatal(err)
		}
		note(lead, key, "expired:gone", `Run [scripts/clean.ps1](host:win-old).`).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		gone := w.Agent("impl-5", "win-gone", "implementer")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE connection SET revoked_at = ? WHERE id = ?",
			w.Clock.NowMs()-1, gone.ConnectionID); err != nil {
			t.Fatal(err)
		}
		note(lead, key, "revoked:gone", `Run [scripts/clean.ps1](host:win-gone).`).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
	})
}

// hostMatches are a redaction_lint refusal's matches.
func hostMatches(p *problem.Problem) []lint.Match {
	b, _ := json.Marshal(p.Extra["matches"])
	var ms []lint.Match
	_ = json.Unmarshal(b, &ms)
	return ms
}

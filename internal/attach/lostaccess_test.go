package attach_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// halfForm is a multipart form of parts, each a name, a filename or "" and
// its bytes, that stops halfway through its last part until release closes.
func halfForm(t *testing.T, release <-chan struct{}, parts ...[3]string) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	cut := 0
	for _, p := range parts {
		h := textproto.MIMEHeader{}
		disp := `form-data; name="` + p[0] + `"`
		if p[1] != "" {
			disp += `; filename="` + p[1] + `"`
		}
		h.Set("Content-Disposition", disp)
		if p[0] == "body" {
			h.Set("Content-Type", "application/json")
		}
		fw, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		cut = buf.Len() + len(p[2])/2
		io.WriteString(fw, p[2])
	}
	mw.Close()
	form := buf.Bytes()
	pr, pw := io.Pipe()
	go func() {
		pw.Write(form[:cut])
		<-release
		pw.Write(form[cut:])
		pw.Close()
	}()
	return pr, mw.FormDataContentType()
}

// TestAccessLostWhileTheBodyArrives (BAT-256): a body has two minutes to
// arrive after its sender was identified, so everything that let the write
// begin is judged again once it has: the credential, the membership and
// what it may do, the workspace, the lint's rules, which kinds of file it
// takes, and a redaction of the same bytes. An upload and an import whose
// sender or workspace changed while half the file had arrived are refused,
// and store nothing.
func TestAccessLostWhileTheBodyArrives(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		ask := func(op string, params apitest.P, b body) {
			t.Helper()
			w.lead.Call(op, params, b).WantStatus(t, http.StatusOK)
		}
		member := func(handle string) apitest.P { return apitest.P{"ws": apitest.PA, "handle": handle} }
		memberVersion := func(handle string) int {
			return w.count("SELECT m.version FROM membership m JOIN actor a ON a.id = m.actor_id WHERE m.workspace_id = ? AND a.handle = ?",
				w.WS(apitest.PA), handle)
		}
		png := string(pngBytes(t, 40, 30))
		text := strings.Repeat("a build log line\n", 40)
		elf := "\x7fELF\x02\x01\x01" + strings.Repeat("\x00", 40)
		secret := strings.Repeat("the staging password\n", 9)
		cases := []struct {
			name, agent string // agent: the sender is an agent of this handle, else a person
			file        string
			noImport    bool // the change is about a file no import takes
			before      func()
			change      func(c *apitest.Client, handle string)
			code        string
		}{
			{name: "removed", change: func(_ *apitest.Client, h string) {
				ask("member.remove", member(h), body{"expected_version": memberVersion(h), "reason": "Left the team"})
			}, code: problem.CodeNotFound},
			{name: "viewer", change: func(_ *apitest.Client, h string) {
				ask("member.update", member(h), body{"expected_version": memberVersion(h), "access": "viewer"})
			}, code: problem.CodeAccessRequired},
			{name: "role", agent: "ag-role", change: func(_ *apitest.Client, h string) {
				ask("member.update", member(h), body{"expected_version": memberVersion(h), "roles": []string{}})
			}, code: problem.CodeRoleNotHeld},
			{name: "session", agent: "ag-session", change: func(c *apitest.Client, _ string) {
				c.Call("session.end", apitest.P{"id": c.SessionID}, body{}).WantStatus(t, http.StatusOK)
			}, code: problem.CodeSessionEnded},
			{name: "connection", agent: "ag-conn", change: func(c *apitest.Client, h string) {
				ask("connection.revoke", apitest.P{"handle": h, "id": c.ConnectionID}, body{"reason": "Retired"})
			}, code: problem.CodeSessionEnded},
			{name: "scopes", agent: "ag-scopes", change: func(c *apitest.Client, h string) {
				ask("connection.update", apitest.P{"handle": h, "id": c.ConnectionID}, body{"scopes": []string{"read"},
					"expected_version": w.count("SELECT version FROM connection WHERE id = ?", c.ConnectionID)})
			}, code: problem.CodeSessionEnded},
			{name: "kind of file", file: elf, noImport: true,
				before: func() { w.setAttachments(apitest.PA, map[string]any{"unlinted_binaries": true}) },
				change: func(*apitest.Client, string) {
					w.setAttachments(apitest.PA, map[string]any{"unlinted_binaries": false})
				}, code: problem.CodeUnsupportedMediaType},
			{name: "redacted bytes", file: secret, noImport: true, change: func(*apitest.Client, string) {
				w.redact(w.uploaded(w.lead, pa7, "same.log", []byte(secret)))
			}, code: problem.CodeContentRedacted},
			{name: "lint rule", file: text + "bluebird\n", noImport: true, change: func(*apitest.Client, string) {
				w.lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "codename", "kind": "literal", "pattern": "bluebird",
					"reason": "The codename stays out of tickets."}).WantStatus(t, http.StatusCreated)
			}, code: problem.CodeRedactionLint},
			{name: "archived", change: func(*apitest.Client, string) {
				ask("workspace.archive", apitest.P{"ws": apitest.PA}, body{})
			}, code: problem.CodeWorkspaceArchived},
		}
		for _, x := range cases {
			if x.before != nil {
				x.before()
			}
			senders, handles := map[string]*apitest.Client{}, map[string]string{}
			ops := []string{"attachment.upload"}
			if !x.noImport {
				ops = append(ops, "doc.import")
			}
			for _, op := range ops {
				h := "p-" + strings.ReplaceAll(x.name, " ", "-") + "-" + op[:3]
				if x.agent != "" {
					h = x.agent + "-" + op[:3]
					senders[op] = w.Agent(h, "box-"+op[:3], "implementer", apitest.WithScopes("read", "write", "attach"))
				} else {
					senders[op] = w.Human(h, apitest.Member, apitest.PA)
					senders[op].CSRF()
				}
				handles[op] = h
			}
			release, done := make(chan struct{}), make(chan *apitest.Response, len(ops))
			free := sync.OnceFunc(func() { close(release) })
			t.Cleanup(free) // a failed change leaves no request waiting for its body
			attached, docs := w.count("SELECT COUNT(*) FROM attachment"), w.count("SELECT COUNT(*) FROM document_version")
			for _, op := range ops {
				file := x.file
				if file == "" {
					file = text
				}
				if op == "attachment.upload" {
					form, ct := halfForm(t, release, [3]string{"idempotency_key", "", w.key("lost")}, [3]string{"file", "build.log", file})
					go func() { done <- senders[op].UploadStream(pa7, form, ct) }()
					continue
				}
				b, _ := json.Marshal(body{"idempotency_key": w.key("lost"), "title": "Checkout notes", "text": "# Checkout\n\n![one](one.png)\n"})
				form, ct := halfForm(t, release, [3]string{"body", "", string(b)}, [3]string{"file", "one.png", png})
				go func() { done <- senders[op].FormStream(op, "/v1/workspaces/PA/docs/import", form, ct) }()
			}
			for end := time.Now().Add(20 * time.Second); len(pendingFiles(t, w)) < len(ops); time.Sleep(5 * time.Millisecond) {
				if len(done) > 0 || time.Now().After(end) {
					free()
					res := <-done
					t.Fatalf("%s: %s is not waiting for its body: %d %.300s", x.name, res.Op, res.Status, res.Body)
				}
			}
			if x.name == "archived" {
				x.change(nil, "")
			} else {
				for _, op := range ops {
					x.change(senders[op], handles[op])
				}
			}
			extra := w.count("SELECT COUNT(*) FROM attachment") - attached
			free()
			for range ops {
				res := <-done
				var p problem.Problem
				_ = json.Unmarshal(res.Body, &p)
				if p.Code != x.code {
					t.Errorf("%s: %s answered %d %.300s; want %s", x.name, res.Op, res.Status, res.Body, x.code)
				}
			}
			if n := w.count("SELECT COUNT(*) FROM attachment") - attached - extra; n != 0 {
				t.Errorf("%s: %d attachments stored", x.name, n)
			}
			if n := w.count("SELECT COUNT(*) FROM document_version") - docs; n != 0 {
				t.Errorf("%s: %d document versions stored", x.name, n)
			}
			if l := pendingFiles(t, w); len(l) != 0 {
				t.Errorf("%s: left pending: %v", x.name, l)
			}
		}
		// What a refused write had promoted goes with the job its refusal
		// queues.
		w.RunJob(t, attach.JobBlobs)
		if l := w.files(); len(l) != 0 {
			t.Errorf("files left once the jobs ran: %v", l)
		}
	})
}

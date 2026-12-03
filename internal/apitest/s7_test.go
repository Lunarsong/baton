package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// s7Values are appendix D1's home-directory path and root path, each
// shorter than the shortest text field a write takes (24 characters).
var s7Values = []struct{ rule, value string }{
	{"home-path", "/Users/alice"},
	{"abs-path", "/opt/app/run"},
}

// s7Step is one step from an input's body to one of its strings: a
// member, a list's first item, or a map's key.
type s7Step struct {
	kind  byte // 'f' a member, 'i' a list's first item, 'k' a map's key
	name  string
	typ   reflect.Type        // the struct, list or map the step enters
	field reflect.StructField // the member, or the list's own field
}

// s7Leaf is one string of a write's body that the lint reads as text: a
// text member, a string inside a text struct, list or map, or a json
// member, into which the test puts an object holding the string.
type s7Leaf struct {
	path  string // as the lint names it: options[0].images[0].caption
	steps []s7Step
	field reflect.StructField // the string's own tags: pattern, enum
	json  bool
}

// s7Skipped counts what the walk leaves out, and why.
type s7Skipped struct{ secret, identifier, enum int }

// s7Leaves lists the strings of spec's body the lint reads as text. Secret
// members are exempt by type (appendix D2); identifier members and
// enumerated strings cannot hold a path, since their pattern or enum
// refuses "/" (TestIdentifierFieldsHavePatterns). Path parameters name
// objects, which stage 2a looks up before the lint, and are never stored.
func s7Leaves(spec *registry.Spec, skipped *s7Skipped) []s7Leaf {
	body, ok := reflect.TypeOf(spec.In).FieldByName("Body")
	if !ok {
		return nil
	}
	var out []s7Leaf
	depth := map[reflect.Type]int{}
	var walk func(t reflect.Type, f reflect.StructField, class, path string, steps []s7Step)
	walk = func(t reflect.Type, f reflect.StructField, class, path string, steps []s7Step) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch class {
		case registry.LintSecret:
			skipped.secret++
			return
		case registry.LintIdentifier:
			skipped.identifier++
			return
		case registry.LintJSON:
			if t.Kind() == reflect.Interface || t.Kind() == reflect.Map || (t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8) {
				out = append(out, s7Leaf{path: s7Join(path, "note"), steps: steps, field: f, json: true})
				return
			}
		}
		switch t.Kind() {
		case reflect.String:
			if class == "" {
				return
			}
			if f.Tag.Get("enum") != "" {
				skipped.enum++
				return
			}
			out = append(out, s7Leaf{path: path, steps: steps, field: f})
		case reflect.Slice, reflect.Array:
			if t.Elem().Kind() == reflect.Uint8 {
				return
			}
			walk(t.Elem(), itemField(f), class, path+"[0]", append(slices.Clone(steps), s7Step{kind: 'i', typ: t, field: f}))
		case reflect.Map:
			walk(t.Elem(), reflect.StructField{}, class, s7Join(path, PA), append(slices.Clone(steps), s7Step{kind: 'k', name: PA, typ: t, field: f}))
		case reflect.Struct:
			if depth[t] > 1 {
				return
			}
			depth[t]++
			defer func() { depth[t]-- }()
			for _, sf := range reflect.VisibleFields(t) {
				if !sf.IsExported() || sf.Anonymous {
					continue
				}
				name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
				if name == "-" {
					continue
				}
				if name == "" {
					name = sf.Name
				}
				c := sf.Tag.Get(registry.LintTag)
				if c == "" {
					c = class
				}
				walk(sf.Type, sf, c, s7Join(path, name), append(slices.Clone(steps), s7Step{kind: 'f', name: name, typ: t, field: sf}))
			}
		}
	}
	walk(body.Type, body, "", "", nil)
	return out
}

func s7Join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// s7Body is spec's example body with leaf set to value: each struct the
// way passes through is its example (every required member), each list
// holds the leaf in its first item, and a json leaf is {"note": value}.
func s7Body(spec *registry.Spec, leaf s7Leaf, value string) map[string]any {
	_, b := Example(spec)
	root, _ := b.(map[string]any)
	if root == nil {
		root = map[string]any{}
	}
	var v any = value
	if leaf.json {
		v = map[string]any{"note": value}
	}
	out, _ := s7Set(root, leaf.steps, v).(map[string]any)
	return out
}

func s7Set(cur any, steps []s7Step, v any) any {
	if len(steps) == 0 {
		return v
	}
	s := steps[0]
	switch s.kind {
	case 'f':
		m, _ := cur.(map[string]any)
		if m == nil {
			m, _ = example(s.typ, reflect.StructField{}).(map[string]any)
		}
		m[s.name] = s7Set(m[s.name], steps[1:], v)
		return m
	case 'i':
		list, _ := cur.([]any)
		if len(list) == 0 {
			// The list's example holds as many items as it needs
			// (minItems); one at least, for the leaf.
			list, _ = example(s.typ, s.field).([]any)
			if len(list) == 0 {
				list = []any{example(s.typ.Elem(), itemField(s.field))}
			}
		}
		list[0] = s7Set(list[0], steps[1:], v)
		return list
	default:
		m, _ := cur.(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		m[s.name] = s7Set(m[s.name], steps[1:], v)
		return m
	}
}

// s7Refused reports whether a string's own pattern refuses value. The
// schema then refuses it before the lint runs, with 400 validation_failed
// naming it; otherwise the lint does, with 422 redaction_lint. Either way
// nothing is stored.
func s7Refused(leaf s7Leaf, value string) (pattern bool) {
	p := leaf.field.Tag.Get("pattern")
	return p != "" && !regexp.MustCompile(p).MatchString(value)
}

// s7Matches are a redaction_lint refusal's matches.
func s7Matches(p *problem.Problem) []lint.Match {
	b, _ := json.Marshal(p.Extra["matches"])
	var ms []lint.Match
	_ = json.Unmarshal(b, &ms)
	return ms
}

// s7Named reports whether matches name field under rule, with a fix.
func s7Named(ms []lint.Match, field, rule string) bool {
	for _, m := range ms {
		if m.Field == field && m.Rule == rule && m.Rewrite != "" {
			return true
		}
	}
	return false
}

// s7Counts counts every table's rows.
func s7Counts(t *testing.T, w *World) map[string]int {
	t.Helper()
	ctx := context.Background()
	out := map[string]int{}
	for _, tb := range s7Tables(t, w) {
		var n int
		if err := w.store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+tb).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[tb] = n
	}
	return out
}

func s7Tables(t *testing.T, w *World) []string {
	t.Helper()
	q := "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
	if w.Engine == store.Postgres {
		q = "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name"
	}
	rows, err := w.store.R.QueryContext(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

// s7Holding lists table.column for every value of every table that holds
// one of words: the full dump.
func s7Holding(t *testing.T, w *World, words ...string) []string {
	t.Helper()
	ctx := context.Background()
	var out []string
	for _, tb := range s7Tables(t, w) {
		rs, err := w.store.R.QueryContext(ctx, "SELECT * FROM "+tb)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rs.Columns()
		for rs.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for i, v := range vals {
				var s string
				switch x := v.(type) {
				case string:
					s = x
				case []byte:
					s = string(x)
				}
				for _, word := range words {
					// JSON escapes "/" nowhere Baton writes it, but a
					// payload may: look for both spellings.
					if strings.Contains(s, word) || strings.Contains(s, strings.ReplaceAll(word, "/", `\/`)) {
						out = append(out, tb+"."+cols[i])
					}
				}
			}
		}
		rs.Close()
	}
	return out
}

// s7Files lists the regular files under the data directory's blobs/:
// pending/ and the stored objects.
func s7Files(t *testing.T, w *World) []string {
	t.Helper()
	var out []string
	root := filepath.Join(w.DataDir(), "blobs")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// s7Bookkeeping are the tables a refused request may still add to: the
// security-event stream records each lint refusal by rule id, never its
// text (appendix A3), and a credential's use and a session's last seen are
// bookkeeping outside any command (appendix E2).
var s7Bookkeeping = map[string]bool{"security_event": true}

// TestEveryTextFieldRefusesAbsolutePath is S7 over every text field (slice
// 4 plan, section 7; appendix D1, D2): each string of every write's body
// that the lint reads as text, 2c's and slice 4's included, nested ones,
// json members and an upload's metadata included, gets a home-directory
// path and then a root path. Each is refused with 422 redaction_lint
// naming the field, the rule and a fix; a string whose own pattern refuses
// "/" is refused by the schema first, with 400 validation_failed naming
// it. The event head and the idempotency records never move, no table
// gains a row but the security-event stream's, no column of any table
// holds either path, and blobs/ (pending/ and the store) stays empty. An
// upload's file holding a path is refused the same way, and its file
// part's filename is stored as its base name alone, so no path reaches a
// row. Guards lint_hook, attach_lint_first.
func TestEveryTextFieldRefusesAbsolutePath(t *testing.T) {
	for _, v := range s7Values {
		ms := lint.Defaults().Check([]lint.Field{{Name: "v", Value: v.value, Class: lint.Text}})
		if !s7Named(ms, "v", v.rule) {
			t.Fatalf("the lint does not find %s in %q: %+v", v.rule, v.value, ms)
		}
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := New(t, engine)
		ctx := context.Background()
		lead := w.Lead()
		// arcs_propose lets proposal.create of focus.change reach the lint (R258).
		agent := w.Agent("impl-1", "box-a", "implementer", WithScopes("read", "write", "attach", "decide", "propose", "provision", "arcs_propose"))
		var created api.PersonCreateOut
		lead.Call("person.create", nil, map[string]any{"handle": "pat"}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		invited := w.Anonymous().WithToken(LinkToken(created.InvitationLink))
		var tk api.TicketCreateOut
		agent.Call("ticket.create", P{"ws": PA}, map[string]any{"idempotency_key": "s7:ticket", "title": "Receipt layout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)

		caller := func(s *registry.Spec) *Client {
			switch {
			case s.Creds&registry.Web != 0:
				return lead
			case s.Creds&registry.AgentSession != 0:
				return agent
			case s.Creds&registry.Connection != 0:
				return agent.Connection()
			case s.Creds&registry.Link != 0:
				return invited
			}
			return w.Anonymous().From("10.200.0.10")
		}

		baseCounts := s7Counts(t, w)
		var head, keys int
		count := func() (int, int) {
			var e, k int
			if err := w.store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&e); err != nil {
				t.Fatal(err)
			}
			if err := w.store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM idempotency").Scan(&k); err != nil {
				t.Fatal(err)
			}
			return e, k
		}
		head, keys = count()

		var skipped s7Skipped
		linted, schema, n := 0, 0, 0
		for _, s := range w.registry.Specs() {
			if !s.IsWrite() || s.Name == "attachment.upload" || s.Name == "setup.complete" {
				continue
			}
			leaves := s7Leaves(s, &skipped)
			c := caller(s)
			params, _ := Example(s)
			if _, ok := params["key"]; ok && s.Stream.Kind == registry.StreamTicket {
				params["key"] = tk.Ticket.Key
			}
			var bodies []s7Request
			for _, leaf := range leaves {
				switch {
				case s.IsBatch() && leaf.path == "answers[0].decision":
					// An item's decision names the decision its command
					// answers, as a path parameter does: stage 2a looks it
					// up before the lint, and it is never stored.
					continue
				case s.Name == "proposal.create" && leaf.json:
					// A proposal's body is its operation's own body, linted
					// as that operation's input (B1-G6): every proposable
					// operation's strings, named under body.
					for _, op := range strings.Split(api.ProposableOperations, ",") {
						target, _ := w.registry.Spec(op)
						opParams, _ := Example(target)
						delete(opParams, "ws")
						for _, l := range s7Leaves(target, &skipped) {
							l := l
							bodies = append(bodies, s7Request{leaf: s7Leaf{path: "body." + l.path, field: l.field}, build: func(value string) map[string]any {
								return map[string]any{"operation": op, "params": map[string]string(opParams), "body": s7Body(target, l, value),
									"reason": "Needs a change."}
							}})
						}
					}
					continue
				}
				bodies = append(bodies, s7Request{leaf: leaf, build: func(value string) map[string]any { return s7Body(s, leaf, value) }})
			}
			for _, rq := range bodies {
				leaf := rq.leaf
				for _, v := range s7Values {
					n++
					b := rq.build(v.value)
					if s7HasMember(s, "idempotency_key") {
						b["idempotency_key"] = fmt.Sprintf("s7:%d", n)
					}
					r := c.Call(s.Name, params, b)
					label := fmt.Sprintf("%s %s=%s", s.Name, leaf.path, v.value)
					switch {
					case s7Refused(leaf, v.value):
						// A proposal's body is linted before its operation's
						// schema is checked, so either refusal names it.
						p := s7Problem(t, r)
						switch {
						case r.Status == http.StatusBadRequest && p.Code == problem.CodeValidationFailed && s7FieldNamed(p.Field, leaf.path) && p.Fix != "":
							schema++
						case s.Name == "proposal.create" && r.Status == http.StatusUnprocessableEntity && p.Code == problem.CodeRedactionLint &&
							s7Named(s7Matches(p), leaf.path, v.rule):
							linted++
						default:
							t.Errorf("%s: %d %s; want 400 validation_failed naming the field", label, r.Status, r.Body)
						}
					case s.IsBatch():
						// Each item is its own command; its result carries
						// the refusal, named within the item (ruling R45). A
						// field of the whole call, as ticket.transition_many's
						// to, is each item's own field of that name.
						item := leaf.path
						if i := strings.Index(leaf.path, "]."); i >= 0 {
							item = leaf.path[i+2:]
						}
						if r.Status != http.StatusOK || !bytes.Contains(r.Body, []byte(`"redaction_lint"`)) ||
							!bytes.Contains(r.Body, []byte(`"field":"`+item+`"`)) || !bytes.Contains(r.Body, []byte(`"rule":"`+v.rule+`"`)) {
							t.Errorf("%s: %d %s; want the item refused with redaction_lint naming %s and %s", label, r.Status, r.Body, item, v.rule)
						}
						linted++
					default:
						p := s7Problem(t, r)
						if r.Status != http.StatusUnprocessableEntity || p.Code != problem.CodeRedactionLint || !s7Named(s7Matches(p), leaf.path, v.rule) {
							t.Errorf("%s: %d %s; want 422 redaction_lint naming the field, %s and a fix", label, r.Status, r.Body, v.rule)
						}
						linted++
					}
					if e, k := count(); e != head || k != keys {
						t.Errorf("%s: the event head moved by %d and the idempotency records by %d", label, e-head, k-keys)
						head, keys = e, k
					}
				}
			}
		}

		// The upload's metadata, and its file, each holding a path.
		for _, v := range s7Values {
			n++
			r := agent.Upload(tk.Ticket.Key, "build.log", []byte("build started\n"),
				UploadForm{IdempotencyKey: fmt.Sprintf("s7:%d", n), Meta: map[string]string{"note": v.value}, FileType: "text/plain"})
			if p := s7Problem(t, r); r.Status != http.StatusUnprocessableEntity || p.Code != problem.CodeRedactionLint || !s7Named(s7Matches(p), "meta.note", v.rule) {
				t.Errorf("attachment.upload meta.note=%s: %d %s; want 422 redaction_lint naming meta.note", v.value, r.Status, r.Body)
			}
			n++
			r = agent.Upload(tk.Ticket.Key, "build.log", []byte("build started\nwrote "+v.value+"/build.log\n"),
				UploadForm{IdempotencyKey: fmt.Sprintf("s7:%d", n), FileType: "text/plain"})
			if p := s7Problem(t, r); r.Status != http.StatusUnprocessableEntity || p.Code != problem.CodeRedactionLint || !s7Line(s7Matches(p), 2, v.rule) {
				t.Errorf("attachment.upload's file with %s on line 2: %d %s; want 422 redaction_lint naming line 2", v.value, r.Status, r.Body)
			}
			linted += 2
			if e, k := count(); e != head || k != keys {
				t.Errorf("attachment.upload with %s: the event head moved by %d and the idempotency records by %d", v.value, e-head, k-keys)
				head, keys = e, k
			}
		}

		t.Logf("%d requests: %d refused by the lint, %d by a string's own pattern; left out %d secret members, %d identifiers, %d enumerated strings",
			n, linted, schema, skipped.secret, skipped.identifier, skipped.enum)
		if linted < 300 {
			t.Errorf("only %d strings reached the lint", linted)
		}
		after := s7Counts(t, w)
		for tb, c := range after {
			if c != baseCounts[tb] && !s7Bookkeeping[tb] {
				t.Errorf("%s: %d rows, %d before", tb, c, baseCounts[tb])
			}
		}
		words := []string{s7Values[0].value, s7Values[1].value}
		if got := s7Holding(t, w, words...); len(got) > 0 {
			t.Errorf("a path is stored in %v", got)
		}
		if files := s7Files(t, w); len(files) > 0 {
			t.Errorf("blobs/ holds %v", files)
		}

		// A file part's filename is its base name alone: a path sent with
		// it is dropped before the lint, the row or any event sees it.
		for i, name := range []string{"/Users/alice/receipt.txt", `C:\Users\alice\receipt.txt`} {
			var up api.AttachmentUploadOut
			agent.Upload(tk.Ticket.Key, name, []byte("receipt\n"), UploadForm{IdempotencyKey: fmt.Sprintf("s7:name:%d", i), FileType: "text/plain"}).
				WantStatus(t, http.StatusCreated).JSON(t, &up)
			var stored string
			if err := w.store.R.QueryRowContext(ctx, "SELECT filename FROM attachment WHERE id = ?", up.Attachment.ID).Scan(&stored); err != nil || stored != "receipt.txt" {
				t.Errorf("the filename %q is stored as %q (%v)", name, stored, err)
			}
		}
		if got := s7Holding(t, w, "/Users/alice", `\Users\alice`, `\\Users\\alice`); len(got) > 0 {
			t.Errorf("a filename's path is stored in %v", got)
		}
		w.Check(t)

		// setup.complete takes the setup link, which only a first start
		// has: its display name, in a world of its own.
		bare := NewBare(t, engine)
		setup := bare.Anonymous().WithToken(LinkToken(bare.SetupLink()))
		spec, _ := bare.registry.Spec("setup.complete")
		for _, leaf := range s7Leaves(spec, &skipped) {
			for _, v := range s7Values {
				b := s7Body(spec, leaf, v.value)
				r := setup.Call("setup.complete", nil, b)
				p := s7Problem(t, r)
				if s7Refused(leaf, v.value) {
					if r.Status != http.StatusBadRequest || p.Code != problem.CodeValidationFailed || !s7FieldNamed(p.Field, leaf.path) {
						t.Errorf("setup.complete %s=%s: %d %s; want 400 validation_failed naming the field", leaf.path, v.value, r.Status, r.Body)
					}
					continue
				}
				if r.Status != http.StatusUnprocessableEntity || p.Code != problem.CodeRedactionLint || !s7Named(s7Matches(p), leaf.path, v.rule) {
					t.Errorf("setup.complete %s=%s: %d %s; want 422 redaction_lint naming the field", leaf.path, v.value, r.Status, r.Body)
				}
			}
		}
		if got := s7Holding(t, bare, words...); len(got) > 0 {
			t.Errorf("setup.complete stored a path in %v", got)
		}
	})
}

// s7Request is one string of a write and how to build the body that
// carries a value in it.
type s7Request struct {
	leaf  s7Leaf
	build func(value string) map[string]any
}

// s7HasMember reports whether spec's body has the JSON member name.
func s7HasMember(spec *registry.Spec, name string) bool {
	body, ok := reflect.TypeOf(spec.In).FieldByName("Body")
	if !ok {
		return false
	}
	for _, f := range reflect.VisibleFields(body.Type) {
		if n, _, _ := strings.Cut(f.Tag.Get("json"), ","); n == name {
			return true
		}
	}
	return false
}

// s7Problem decodes a problem document, or an empty one.
func s7Problem(t *testing.T, r *Response) *problem.Problem {
	t.Helper()
	var p problem.Problem
	_ = json.Unmarshal(r.Body, &p)
	return &p
}

// s7FieldNamed reports whether a validation_failed's field names path:
// the schema names it from the body ("body.options[0].label").
func s7FieldNamed(field, path string) bool {
	return field == path || strings.HasSuffix(field, "."+path) || strings.HasSuffix(field, path)
}

// s7Line reports whether matches name rule on line.
func s7Line(ms []lint.Match, line int, rule string) bool {
	for _, m := range ms {
		if m.Line == line && m.Rule == rule {
			return true
		}
	}
	return false
}

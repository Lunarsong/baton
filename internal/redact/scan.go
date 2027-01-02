package redact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/textstore"
)

// scanLint is lint.scan (slice 4 plan, section 2; ruling 37): the stored
// text the workspace's current ruleset matches, by place and rule, never
// the text. scope=rows reads every registered place's rows, scope=events
// the payloads written under an older ruleset, and scope=attachments the
// files, through the attachment scanner. A page holds at most limit hits
// or 8 KB, and ends by how much it read too, so it may hold none and a next;
// it is continued with after.
func scanLint(ctx context.Context, c *core.ReadCmd, in *api.LintScanIn) (*api.LintScanOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	var out *api.LintScanOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rules, err := lint.ForWorkspace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		out = &api.LintScanOut{Hits: []api.LintScanHit{}, Ruleset: int(rules.Version)}
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&out.AsOfSeq); err != nil {
			return err
		}
		switch in.Scope {
		case "events":
			return scanEvents(ctx, q, c.WS, rules, in.After, limit, out)
		case "attachments":
			s := textstore.Scanner()
			if s == nil {
				return problem.Internal("lint.scan of attachments needs the attachment scanner, which is not registered.")
			}
			hits, next, err := s.Scan(ctx, q, c.WS, rules, in.After, limit)
			if err != nil {
				return err
			}
			out.Hits, out.Next = hits, next
			if fitScan(out); len(out.Hits) < len(hits) { // the next is then after the last that went
				_, out.Next, err = s.Scan(ctx, q, c.WS, rules, in.After, len(out.Hits))
			}
			return err
		}
		return scanRows(ctx, q, c.WS, c.WSKey, rules, in.After, limit, out)
	})
	return out, err
}

var guardScanTicket = guard.Declare("scan_hit_ticket",
	"lint.scan's row hits name no ticket or decision, so the Lint page cannot link a hit to its place")

// placeKeys finds the key a row hit's place goes by, once per row: the
// ticket its text is on (PA-9), or for a decision's text and an answer's
// the decision's key (PA-D7), or a proposal's (PA-P3); "" for a template
// version, on none.
type placeKeys map[string]string

// placeKey reads one: the ticket's, the decision's or the proposal's
// number, by the row.
var placeKey = map[string]string{
	"ticket":          `SELECT 'T', number FROM ticket WHERE workspace_id = ? AND id = ?`,
	"summary":         `SELECT 'T', number FROM ticket WHERE workspace_id = ? AND id = ?`,
	"entry":           `SELECT 'T', t.number FROM entry x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"item":            `SELECT 'T', t.number FROM item x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"link":            `SELECT 'T', t.number FROM link x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"wait":            `SELECT 'T', t.number FROM wait x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"claim":           `SELECT 'T', t.number FROM claim x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"decision":        `SELECT 'D', number FROM decision WHERE workspace_id = ? AND id = ?`,
	"decision_answer": `SELECT 'D', d.number FROM decision_answer x JOIN decision d ON d.id = x.decision_id WHERE x.workspace_id = ? AND x.id = ?`,
	// A leaning is its decision's, or its approval wait's ticket's.
	"leaning": `SELECT CASE WHEN x.subject = 'decision' THEN 'D' ELSE 'T' END, COALESCE(d.number, t.number) FROM leaning x
		LEFT JOIN decision d ON x.subject = 'decision' AND d.workspace_id = x.workspace_id AND d.id = x.subject_id
		LEFT JOIN wait w ON x.subject = 'approval' AND w.workspace_id = x.workspace_id AND w.id = x.subject_id
		LEFT JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
		WHERE x.workspace_id = ? AND x.id = ?`,
	"attachment": `SELECT 'T', t.number FROM attachment x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"proposal":   `SELECT 'P', number FROM proposal WHERE workspace_id = ? AND id = ?`,
	// A document is its ticket, and its versions, comments and asks are on
	// it (R333); a document's events name its ticket's id.
	"document":         `SELECT 'T', number FROM ticket WHERE workspace_id = ? AND id = ?`,
	"document_version": `SELECT 'T', t.number FROM document_version x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"document_comment": `SELECT 'T', t.number FROM document_comment x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	"document_ask":     `SELECT 'T', t.number FROM document_ask x JOIN ticket t ON t.id = x.ticket_id WHERE x.workspace_id = ? AND x.id = ?`,
	// A judged pair is its first ticket's.
	"similar_pair": `SELECT 'T', t.number FROM similar_pair x JOIN ticket t ON t.id = x.ticket_a_id WHERE x.workspace_id = ? AND x.id = ?`,
}

func (p placeKeys) of(ctx context.Context, q store.Queryer, ws int64, wsKey, object, id string) (string, error) {
	query, ok := placeKey[object]
	if !ok {
		return "", nil
	}
	if key, done := p[object+":"+id]; done {
		return key, nil
	}
	var kind string
	var number int64
	err := q.QueryRowContext(ctx, query, ws, id).Scan(&kind, &number)
	if store.IsNoRows(err) {
		p[object+":"+id] = ""
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s-%d", wsKey, number)
	if kind != "T" {
		key = fmt.Sprintf("%s-%s%d", wsKey, kind, number)
	}
	p[object+":"+id] = key
	return key, nil
}

var guardScanPage = guard.Declare("scan_page",
	"a page of lint.scan reads the workspace's every text, or 2,000 events however long, before it ends, which on a large one takes longer than a read may")

const (
	// scanPageRows and scanPageText are how many texts a page of the rows, and
	// how many bytes of them a page of the rows or the events, reads at most,
	// and one text more: some tenths of a second of work, where a read has 5
	// seconds (BAT-339).
	scanPageRows = 5_000
	scanPageText = 2 << 20
)

// scanRows lints the registered places' rows in a fixed order: by column,
// then by row id, after the cursor (column index:row id). A lint rule's
// and an allow entry's rows are left out: their patterns are what the
// rules match, and a confidential one never reaches a token, which may
// call the scan; their events are read by the event pass.
func scanRows(ctx context.Context, q store.Queryer, ws int64, wsKey string, rules *lint.Rules, after string, limit int, out *api.LintScanOut) error {
	cols := []textstore.Column{}
	for _, c := range textstore.Columns() {
		if c.Object != "attachment" && c.Object != "lint_rule" && c.Object != "lint_allow" {
			cols = append(cols, c)
		}
	}
	places := placeKeys{}
	startCol, startID := 0, ""
	if after != "" {
		i, id, ok := strings.Cut(after, ":")
		n, err := strconv.Atoi(i)
		if !ok || err != nil || n < 0 {
			return problem.Validation("after", "after is the next of the previous call.")
		}
		startCol, startID = n, id
	}
	rowsLeft, textLeft := scanPageRows, scanPageText
	if guardScanPage.Off() {
		rowsLeft, textLeft = math.MaxInt32, math.MaxInt
	}
	for ci := startCol; ci < len(cols); ci++ {
		c := cols[ci]
		tb := tables[c.Object]
		from := ""
		if ci == startCol {
			from = startID
		}
		rows, err := q.QueryContext(ctx, `SELECT `+tb.idCol+`, `+c.Column+` FROM `+c.Table+` WHERE workspace_id = ? AND `+tb.idCol+` > ?
			AND `+c.Column+` IS NOT NULL`+onlyHeld(c.Object)+` ORDER BY `+tb.idCol+` LIMIT ?`, ws, from, rowsLeft)
		if err != nil {
			return err
		}
		type rowText struct{ id, text string }
		var all []rowText
		for textLeft > 0 && rows.Next() {
			var id string
			var v any
			if err := rows.Scan(&id, &v); err != nil {
				rows.Close()
				return err
			}
			s, _ := v.(string)
			if b, ok := v.([]byte); ok {
				s = string(b)
			}
			all = append(all, rowText{id, s})
			rowsLeft, textLeft = rowsLeft-1, textLeft-len(s)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		prev := from
		for _, r := range all {
			fields, rs := fieldsOf(c.Column, r.text, len(c.Paths) > 0), rules
			if c.Object == "entry" && c.Column == "body" && strings.Contains(r.text, hostTarget) && !guardScanMarks.Off() {
				var payload string
				err := q.QueryRowContext(ctx, `SELECT payload FROM event WHERE workspace_id = ? AND type || '' = 'entry.appended' AND object_id = ?`,
					ws, r.id).Scan(&payload)
				if err != nil && !store.IsNoRows(err) {
					return err
				}
				if hosts := markedHosts(payload); len(hosts) > 0 {
					fields[0].Marks, fields[0].Code, rs = true, mdref.Code(r.text), rules.WithHosts(hosts, "")
				}
			}
			var hits []api.LintScanHit
			for _, m := range rs.Check(fields) {
				hits = append(hits, api.LintScanHit{Object: c.Object, ID: r.id, Field: m.Field, Line: m.Line, Start: m.Start, End: m.End,
					Rule: m.Rule})
			}
			if len(hits) > 0 && !guardScanTicket.Off() {
				key, err := places.of(ctx, q, ws, wsKey, c.Object, r.id)
				if err != nil {
					return err
				}
				for i := range hits {
					hits[i].Ticket = key
				}
			}
			first := len(out.Hits) == 0
			if !fits(out, hits) {
				if first { // the row went, cut
					prev = r.id
				}
				out.Next = fmt.Sprintf("%d:%s", ci, prev)
				return nil
			}
			out.Hits = append(out.Hits, hits...)
			prev = r.id
			if len(out.Hits) >= limit {
				out.Next = fmt.Sprintf("%d:%s", ci, r.id)
				return nil
			}
		}
		if rowsLeft <= 0 || textLeft <= 0 { // the column may have more
			out.Next = fmt.Sprintf("%d:%s", ci, prev)
			return nil
		}
	}
	return nil
}

// fits reports whether a page with more hits stays within 8 KB; a page's
// first row always goes, cut to what fits, and the page ends after it: what is
// cut is more of a text that the page names.
func fits(out *api.LintScanOut, more []api.LintScanHit) bool {
	if len(more) == 0 {
		return true
	}
	p := *out
	p.Hits = append(append([]api.LintScanHit(nil), out.Hits...), more...)
	p.Next = "0000000000:e_00000000000000000000000000"
	if core.EncodedLen(&p) <= core.PageBudget {
		return true
	}
	if len(out.Hits) == 0 {
		for len(more) > 1 {
			more = more[:len(more)-1]
			p.Hits = more
			if core.EncodedLen(&p) <= core.PageBudget {
				break
			}
		}
		out.Hits = append(out.Hits, more...)
	}
	return false
}

// guardScanMarks is the scans' reading of an entry's marks (R209): an
// entry's body is linted with the marks and hosts its event records.
var guardScanMarks = guard.Declare("scan_marks",
	"the scans read an entry's body without the marks its event records, so a path it marks is a hit")

// hostTarget is what every host mark holds, for a cheap test.
const hostTarget = "](host:"

// markPath is the field of a marked path in an entry.appended event's
// payload: the path as stored.
var markPath = regexp.MustCompile(`^marks\[[0-9]+\]\.path$`)

// markedHosts are the hosts an entry.appended event's payload records its
// body's marks on (R209): accepted when the entry was written, so accepted
// for it still, though a host has since gone. Nil when it records none.
func markedHosts(payload string) []string {
	var p struct {
		Marks []api.HostMark `json:"marks"`
	}
	if json.Unmarshal([]byte(payload), &p) != nil {
		return nil
	}
	var out []string
	for _, m := range p.Marks {
		out = append(out, m.Host)
	}
	return out
}

// entryMarks are the hosts an entry's event records its marks on, read
// only when its payload may hold one.
func entryMarks(object, payload string) []string {
	if object != "entry" || !strings.Contains(payload, hostTarget) || guardScanMarks.Off() {
		return nil
	}
	return markedHosts(payload)
}

// guardScanVersion is the event scan's: it reads the events the current
// ruleset has not checked (TestScanSinceVersion).
var guardScanVersion = guard.Declare("scan_version",
	"the event scan reads the events written under the current ruleset instead of those written under an older one")

// scanEvents lints the payloads of the workspace's events written under an
// older ruleset than its current one, after the cursor (a sequence
// number).
func scanEvents(ctx context.Context, q store.Queryer, ws int64, rules *lint.Rules, after string, limit int, out *api.LintScanOut) error {
	var from int64
	if after != "" {
		n, err := strconv.ParseInt(after, 10, 64)
		if err != nil || n < 0 {
			return problem.Validation("after", "after is the next of the previous call.")
		}
		from = n
	}
	older := "<"
	if guardScanVersion.Off() {
		older = "="
	}
	textLeft := scanPageText
	if guardScanPage.Off() {
		textLeft = math.MaxInt
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, object_type, object_id, payload, lint_ruleset_version FROM event WHERE workspace_id = ? AND seq > ?
		AND redacted = 0 AND lint_ruleset_version `+older+` ? ORDER BY seq LIMIT 2000`, ws, from, rules.Version)
	if err != nil {
		return err
	}
	type ev struct {
		seq, version     int64
		object, id, body string
	}
	var evs []ev
	for textLeft > 0 && rows.Next() {
		var e ev
		if err := rows.Scan(&e.seq, &e.object, &e.id, &e.body, &e.version); err != nil {
			rows.Close()
			return err
		}
		evs = append(evs, e)
		textLeft -= len(e.body)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	prev := from
	for _, e := range evs {
		// An entry's event is linted with the marks it records: its body
		// as the rows' scan reads it, and each marked path as stored passes
		// the path rules.
		fields, rs, marked := fieldsOf("", e.body, true), rules, false
		if hosts := entryMarks(e.object, e.body); len(hosts) > 0 {
			rs, marked = rules.WithHosts(hosts, ""), true
			for i := range fields {
				if fields[i].Name == "body" {
					fields[i].Marks, fields[i].Code = true, mdref.Code(fields[i].Value)
				}
			}
		}
		var hits []api.LintScanHit
		for _, m := range rs.Check(fields) {
			if marked && markPath.MatchString(m.Field) && lint.IsPathRule(m.Rule) {
				continue
			}
			hits = append(hits, api.LintScanHit{Object: e.object, ID: e.id, Field: m.Field, Seq: e.seq, Start: m.Start, End: m.End,
				Rule: m.Rule, Ruleset: int(e.version)})
		}
		first := len(out.Hits) == 0
		if !fits(out, hits) {
			if first { // the event went, cut
				prev = e.seq
			}
			out.Next = strconv.FormatInt(prev, 10)
			return nil
		}
		out.Hits = append(out.Hits, hits...)
		prev = e.seq
		if len(out.Hits) >= limit {
			out.Next = strconv.FormatInt(e.seq, 10)
			return nil
		}
	}
	if len(evs) == 2000 || textLeft <= 0 {
		out.Next = strconv.FormatInt(evs[len(evs)-1].seq, 10)
	}
	return nil
}

// fieldsOf is a stored value as fields to lint: the text whole, or each
// string of a JSON value under its path.
func fieldsOf(name, value string, isJSON bool) []lint.Field {
	if !isJSON {
		return []lint.Field{{Name: name, Value: value, Class: lint.Text}}
	}
	var doc any
	if err := json.Unmarshal([]byte(value), &doc); err != nil {
		return []lint.Field{{Name: name, Value: value, Class: lint.Text}}
	}
	var out []lint.Field
	var walk func(v any, path string)
	walk = func(v any, path string) {
		switch x := v.(type) {
		case string:
			out = append(out, lint.Field{Name: path, Value: x, Class: lint.Text})
		case []any:
			for i, e := range x {
				walk(e, fmt.Sprintf("%s[%d]", path, i))
			}
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				p := k
				if path != "" {
					p = path + "." + k
				}
				walk(x[k], p)
			}
		}
	}
	walk(doc, name)
	return out
}

// fitScan keeps a page within 8 KB with the cursor it then carries, its last
// hits left for the next call.
func fitScan(out *api.LintScanOut) {
	n := core.FitPage(len(out.Hits), core.PageBudget, func(k int) int {
		p := *out
		p.Hits = out.Hits[:k]
		p.Next = "0000000000:at_00000000000000000000000000:000000"
		return core.EncodedLen(&p)
	})
	out.Hits = out.Hits[:n]
}

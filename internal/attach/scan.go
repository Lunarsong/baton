package attach

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/decode"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/store"
)

// scanBudget is how much decoded text one scan call reads before it ends,
// after the file that passes it: some tenths of a second of work, where a read
// has 5 seconds (BAT-339), and within ruling 37's 64 MB.
const scanBudget = 2 << 20

// guardScan is the scan's reading of files.
var guardScan = guard.Declare("scan_attachments", "lint.scan of attachments reads no file, so a rule added after a file was stored never finds it")

// Scanner is lint.scan's reader of attachments (slice 4 plan, ruling 37):
// the live text attachments, archive members and pictures' metadata
// linted under an older ruleset than the workspace's, read outside the
// lock, some 2 MB of decoded text a call, continued with next. A hit
// names the attachment and its line, the member and its line, or the
// metadata field, never the text. It stores nothing. internal/app
// registers it with textstore.UseScanner.
type Scanner struct{}

// NewScanner returns the scanner.
func NewScanner() Scanner { return Scanner{} }

// cursor is where a scan continues: after the attachment of created_seq
// seq, or within it, skip hits already given.
type cursor struct {
	seq  int64
	id   string
	skip int
}

func parseCursor(s string) (cursor, error) {
	if s == "" {
		return cursor{}, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return cursor{}, problem.Validation("after", "after is the next of the previous call.")
	}
	seq, err1 := strconv.ParseInt(parts[0], 10, 64)
	skip, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || seq < 0 || skip < 0 {
		return cursor{}, problem.Validation("after", "after is the next of the previous call.")
	}
	return cursor{seq: seq, id: parts[1], skip: skip}, nil
}

func (c cursor) String() string { return fmt.Sprintf("%d:%s:%d", c.seq, c.id, c.skip) }

// Scan reads the next page of hits.
func (Scanner) Scan(ctx context.Context, q store.Queryer, ws int64, rules *lint.Rules, after string, limit int) ([]api.LintScanHit, string, error) {
	cur, err := parseCursor(after)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 {
		limit = 20
	}
	hits := []api.LintScanHit{}
	if guardScan.Off() {
		return hits, "", nil
	}
	st := Store()
	if st == nil {
		return nil, "", problem.StorageUnavailable("No attachment store is open.")
	}
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.created_seq, a.blob_sha256, a.size, a.meta, a.lint_ruleset_version, w.key || '-' || CAST(t.number AS TEXT), a.kind
		FROM attachment a JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id JOIN workspace w ON w.id = a.workspace_id
		WHERE a.workspace_id = ? AND a.linted = 1 AND a.lint_ruleset_version < ? AND a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL
		AND (a.created_seq > ? OR (a.created_seq = ? AND a.id >= ?)) ORDER BY a.created_seq, a.id LIMIT 1000`,
		ws, rules.Version, cur.seq, cur.seq, cur.id)
	if err != nil {
		return nil, "", err
	}
	type item struct {
		id, sha, meta, ticket string
		kind                  string
		seq, size, ruleset    int64
	}
	var todo []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.seq, &it.sha, &it.size, &it.meta, &it.ruleset, &it.ticket, &it.kind); err != nil {
			rows.Close()
			return nil, "", err
		}
		todo = append(todo, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	budget := int64(scanBudget)
	for _, it := range todo {
		skip := 0
		if it.seq == cur.seq && it.id == cur.id {
			skip = cur.skip
		}
		found, read, err := scanOne(ctx, st, ws, it.sha, it.size, metaCharset(it.meta), it.kind == api.AttachmentPage, rules)
		if err != nil {
			return nil, "", err
		}
		for i, h := range found {
			if i < skip {
				continue
			}
			if len(hits) == limit {
				return hits, cursor{seq: it.seq, id: it.id, skip: i}.String(), nil
			}
			h.ID, h.Ticket, h.Ruleset = it.id, it.ticket, int(it.ruleset)
			hits = append(hits, h)
		}
		budget -= read
		if budget <= 0 {
			// The next attachment starts the next call.
			return hits, cursor{seq: it.seq, id: it.id + "\x7f", skip: 0}.String(), nil
		}
	}
	if len(todo) == 1000 {
		last := todo[len(todo)-1]
		return hits, cursor{seq: last.seq, id: last.id + "\x7f"}.String(), nil
	}
	return hits, "", nil
}

func metaCharset(meta string) string {
	if i := strings.Index(meta, `"charset":"`); i >= 0 {
		rest := meta[i+len(`"charset":"`):]
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			return rest[:j]
		}
	}
	return ""
}

// scanOne lints one stored file with rules: its hits without ids, and the
// bytes of decoded text read.
func scanOne(ctx context.Context, st blobstore.Store, ws int64, sha string, size int64, charset string, page bool, rules *lint.Rules) ([]api.LintScanHit, int64, error) {
	f, err := local(ctx, st, blobstore.Key(ws, sha))
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	info, err := decode.Read(f.ra, f.size, decode.Options{Charset: charset, UnlintedBinaries: true, Page: page})
	if err != nil {
		// A file stored once passed its reading; one that no longer reads
		// has nothing the scan can name.
		return nil, 0, nil
	}
	var out []api.LintScanHit
	names := map[string]string{}
	var fields []lint.Field
	for _, x := range info.Fields {
		fields = append(fields, lint.Field{Name: x.Field, Value: x.Value, Class: lint.Text})
		if strings.HasSuffix(x.Field, ".name") {
			names[strings.TrimSuffix(x.Field, ".name")] = x.Value
		}
	}
	for _, m := range rules.Check(fields) {
		h := api.LintScanHit{Object: "attachment", Start: m.Start, End: m.End, Rule: m.Rule}
		member, field, _ := strings.Cut(m.Field, ": ")
		switch {
		case strings.HasPrefix(m.Field, "members[") && strings.HasSuffix(m.Field, ".name"):
			h.Member, h.Field = names[strings.TrimSuffix(m.Field, ".name")], "member name"
		case strings.HasPrefix(member, "members[") && field != "":
			h.Member, h.Metadata = names[member], strings.TrimPrefix(field, "metadata: ")
		default:
			h.Metadata = strings.TrimPrefix(m.Field, "metadata: ")
		}
		out = append(out, h)
	}
	var read int64
	for _, t := range info.Texts {
		rc, err := t.Open()
		if err != nil {
			return nil, 0, err
		}
		cr := &countReader{r: rc}
		ms, err := rules.CheckText(t.Field, cr)
		rc.Close()
		read += cr.n
		if err != nil {
			return nil, 0, err
		}
		for _, m := range ms {
			h := api.LintScanHit{Object: "attachment", Field: "file", Line: m.Line, Start: m.Start, End: m.End, Rule: m.Rule}
			if t.Name != "" {
				h.Field, h.Member = "", t.Name
			}
			out = append(out, h)
		}
	}
	return out, read, nil
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

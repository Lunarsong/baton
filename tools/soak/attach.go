package main

// Slice 4's part of the soak (slice 4 plan, section 7): attachments,
// pictures, rules and redactions, raced by every worker against the
// pool's tickets.
//
// Agents upload pictures drawn from a small set that moves on every ten
// rounds, so identical bytes race and are stored once; logs, some holding
// a word a workspace rule may refuse; and logs holding a home path, which
// are always refused. They withdraw uploads, their own (which nothing may
// cite, within 24 hours) and others' (refused not_raiser), while every
// worker writes notes citing the same pictures, and some notes hold a
// rule's word; and they raise decisions about a pool ticket whose options
// show its pictures. lead adds and removes a literal rule for each word,
// and redacts pictures, those decisions show among them, and notes, while
// the same bytes are uploaded again and cited; dev-1, a member, is refused
// both. After every round: nothing cites an attachment withdrawn, or
// redacted before the citing write; no note or upload holding a word was
// written while that word's rule was active; one blob per workspace and
// hash; and the app's attachment checks (each workspace's stored_bytes,
// blob_present, the rows against their events), with the attachment_ref
// rescan every 20 rounds and in every full check.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/client"
)

// lintWords are the words lead's rules come and go for; each rule is
// soak-<word>, refusing the word as a literal.
var lintWords = []string{"zq-alpha", "zq-beta", "zq-gamma"}

// attachState is what the soak learnt of its uploads.
type attachState struct {
	epoch    atomic.Int64 // moves the pictures' set on, every ten rounds
	mu       sync.Mutex
	pictures map[int][]byte    // the picture of each index
	words    map[string]string // an uploaded log's attachment id -> the word it holds
}

// picture is the PNG of index i: 24 × 16 pixels whose colours i sets, so
// each index has bytes of its own.
func (s *soak) picture(i int) []byte {
	s.at.mu.Lock()
	defer s.at.mu.Unlock()
	if b, ok := s.at.pictures[i]; ok {
		return b
	}
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{uint8(i * 37), uint8(i*11 + x), uint8(i*5 + y), 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	if s.at.pictures == nil {
		s.at.pictures = map[int][]byte{}
	}
	s.at.pictures[i] = b.Bytes()
	return b.Bytes()
}

// attachOp runs one of slice 4's operations, reporting whether op is one.
func (s *soak) attachOp(ctx context.Context, w *worker, ses session, op string) (string, bool) {
	switch op {
	case "attachment.upload":
		return s.attachUpload(ctx, w, ses), true
	case "attachment.withdraw":
		return s.attachWithdraw(ctx, w, ses), true
	case "attach.cite":
		return s.attachCite(ctx, w, ses), true
	case "attach.raise":
		return s.attachRaise(ctx, w, ses), true
	case "redaction.apply":
		return s.redact(ctx, w, ses), true
	case "lint_rule.change":
		return s.ruleChange(ctx, w, ses), true
	}
	return "", false
}

// answerUpload sends attachment.upload as answerKeyed sends a keyed
// request: resent, identical and uncancelled, while it is cancelled, busy,
// or rate limited while its actor sends two others (each agent here runs
// six workers).
func (s *soak) answerUpload(ctx context.Context, c *client.Client, ticket, name string, data []byte, key string) (*client.Response, string) {
	send := func(ctx context.Context) answer {
		_, res, err := c.Upload(ctx, ticket, name, bytes.NewReader(data), client.UploadForm{IdempotencyKey: key})
		if res != nil {
			return answer{res: res}
		}
		return answer{err: err, cancelled: err != nil && ctx.Err() != nil}
	}
	a := send(ctx)
	code := s.record("attachment.upload", "first", nil, &a)
	for tries := 0; (code == "cancelled" || code == "busy" || code == "rate_limited") && tries < 300; tries++ {
		a = send(context.Background())
		code = s.record("attachment.upload", "retry", nil, &a)
	}
	return a.res, code
}

// attachUpload uploads a picture of the moving set, a log (one in three
// holding a rule's word), or a log holding a home path, to a pool ticket.
func (s *soak) attachUpload(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	w.next++
	var data []byte
	var name, word, expect string
	switch n := w.rng.IntN(10); {
	case n < 6:
		i := int(s.at.epoch.Load())*4 + w.rng.IntN(4)
		data, name = s.picture(i), fmt.Sprintf("shot-%d.png", i)
	case n < 9:
		text := fmt.Sprintf("run %d of worker %d\nchecking out 9c41e7a\nbuild passed\n", w.next, w.id)
		if w.rng.IntN(3) == 0 {
			word = lintWords[w.rng.IntN(len(lintWords))]
			text += "built for " + word + "\n"
		}
		data, name = []byte(text), fmt.Sprintf("run-%d.log", w.next)
	default:
		data, name, expect = []byte("one\ntwo\n/home/alice/checkout/build.log failed\n"), "leak.log", "redaction_lint"
	}
	res, code := s.answerUpload(ctx, ses.c, t.key, name, data, fmt.Sprintf("w%d:upload:%d", w.id, w.next))
	switch code {
	case "cancelled", "transport":
	case "":
		if expect != "" {
			s.bad("attachment.upload by %s: a log holding a home path was stored: %.300s", sl.handle, res.Body)
			break
		}
		var ack api.AttachmentUploadOut
		if !s.unmarshal("attachment.upload", res.Body, &ack) {
			break
		}
		sum := sha256.Sum256(data)
		if want := hex.EncodeToString(sum[:])[:12]; ack.Attachment.SHA256 != want || ack.Attachment.Size != int64(len(data)) {
			s.bad("attachment.upload by %s: the acknowledgement names %s, %d bytes; sent %s, %d", sl.handle, ack.Attachment.SHA256,
				ack.Attachment.Size, want, len(data))
		}
		if word != "" {
			s.at.mu.Lock()
			if s.at.words == nil {
				s.at.words = map[string]string{}
			}
			s.at.words[ack.Attachment.ID] = word
			s.at.mu.Unlock()
		}
		s.checked("attachment.upload")
	default:
		switch {
		case expect != "":
			s.want("attachment.upload", sl, code, res, expect)
		case word != "":
			s.want("attachment.upload", sl, code, res, "redaction_lint", "lint_rules_changed")
		default:
			// The picture's bytes were redacted, by another worker's
			// race or earlier.
			s.want("attachment.upload", sl, code, res, "content_redacted", "lint_rules_changed")
		}
		s.checked("attachment.upload: " + code)
	}
	return code
}

// attachedRow is one attachment of the pool's, as the soak reads it.
type attachedRow struct {
	ticket, id, kind, by string
	withdrawn, redacted  bool
}

// recentAttachments reads the newest attachments of the pool's tickets,
// in every state, pictures only when images is set; where adds a
// condition on a (the attachment).
func (s *soak) recentAttachments(images bool, where string) []attachedRow {
	q := `SELECT k.key, t.number, a.id, a.kind, x.handle, CASE WHEN a.withdrawn_seq IS NULL THEN 0 ELSE 1 END,
		CASE WHEN a.redacted_seq IS NULL THEN 0 ELSE 1 END
		FROM attachment a JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
		JOIN workspace k ON k.id = a.workspace_id JOIN actor x ON x.id = a.created_by WHERE 1 = 1`
	if images {
		q += " AND a.kind = 'image'"
	}
	if where != "" {
		q += " AND " + where
	}
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), q+" ORDER BY a.created_at DESC LIMIT 24")
	if err != nil {
		s.bad("reading attachments: %v", err)
		return nil
	}
	defer rows.Close()
	var out []attachedRow
	for rows.Next() {
		var r attachedRow
		var key string
		var n int64
		var wd, rd int
		if err := rows.Scan(&key, &n, &r.id, &r.kind, &r.by, &wd, &rd); err != nil {
			s.bad("reading attachments: %v", err)
			return nil
		}
		r.ticket, r.withdrawn, r.redacted = fmt.Sprintf("%s-%d", key, n), wd == 1, rd == 1
		out = append(out, r)
	}
	return out
}

// attachWithdraw withdraws a recent upload: its uploader's withdrawal is
// taken, refused while something cites it, refused past 24 hours, or gone
// once withdrawn or redacted; anyone else's is refused not_raiser.
func (s *soak) attachWithdraw(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	rows := s.recentAttachments(false, "")
	if len(rows) == 0 {
		return ""
	}
	r := rows[w.rng.IntN(len(rows))]
	if w.rng.IntN(3) > 0 { // mostly its own
		var own []attachedRow
		for _, x := range rows {
			if x.by == sl.handle {
				own = append(own, x)
			}
		}
		if len(own) > 0 {
			r = own[w.rng.IntN(len(own))]
		}
	}
	w.next++
	res, code := s.answerKeyed(ctx, ses.c, "attachment.withdraw", map[string]string{"key": r.ticket, "id": r.id},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:withdraw:%d", w.id, w.next)})
	switch code {
	case "cancelled", "transport":
	case "":
		if r.by != sl.handle {
			s.bad("attachment.withdraw by %s: %s, uploaded by %s, was withdrawn", sl.handle, r.id, r.by)
		}
		s.checked("attachment.withdraw")
	default:
		if r.by != sl.handle {
			s.want("attachment.withdraw", sl, code, res, "not_raiser")
		} else {
			s.want("attachment.withdraw", sl, code, res, "attachment_in_use", "gone", "withdraw_window_closed")
		}
		s.checked("attachment.withdraw: " + code)
	}
	return code
}

// attachCite appends a note citing one or two of a ticket's recent
// pictures, in any state, so it races their withdrawal and redaction; or,
// one time in four, a note holding a rule's word, which races the rule.
func (s *soak) attachCite(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	w.next++
	key := fmt.Sprintf("w%d:cite:%d", w.id, w.next)
	var ticket, text, word string
	var cited []attachedRow
	if w.rng.IntN(4) == 0 {
		ticket = s.pool[w.rng.IntN(len(s.pool))].key
		word = lintWords[w.rng.IntN(len(lintWords))]
		text = fmt.Sprintf("Note %d from worker %d: built for %s.", w.next, w.id, word)
	} else {
		rows := s.recentAttachments(true, "")
		if len(rows) == 0 {
			return ""
		}
		first := rows[w.rng.IntN(len(rows))]
		ticket, cited = first.ticket, []attachedRow{first}
		for _, r := range rows {
			if r.ticket == ticket && r.id != first.id && len(cited) < 2 && w.rng.IntN(2) == 0 {
				cited = append(cited, r)
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Note %d from worker %d:", w.next, w.id)
		for i, r := range cited {
			fmt.Fprintf(&b, "\n\n![shot %d](attachment:%s)", i+1, r.id)
		}
		text = b.String()
	}
	res, code := s.answerKeyed(ctx, ses.c, "entry.append", map[string]string{"key": ticket},
		map[string]any{"idempotency_key": key, "type": "note", "body": text})
	switch code {
	case "cancelled", "transport":
	case "":
		s.checked("attach.cite")
	default:
		if word != "" {
			s.want("entry.append", sl, code, res, "redaction_lint")
		} else {
			// A cited picture was withdrawn or redacted, before this
			// read or since.
			s.want("entry.append", sl, code, res, "invalid_reference")
		}
		s.checked("attach.cite: " + code)
	}
	return code
}

// attachRaise raises a decision about a pool ticket whose two options show
// its recent pictures, racing their redaction and withdrawal.
func (s *soak) attachRaise(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	rows := s.recentAttachments(true, "a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL")
	if len(rows) == 0 {
		return ""
	}
	first := rows[w.rng.IntN(len(rows))]
	var same []attachedRow
	for _, r := range rows {
		if r.ticket == first.ticket {
			same = append(same, r)
		}
	}
	pics := func(caption string) []map[string]any {
		var out []map[string]any
		for i := 0; i < 1+w.rng.IntN(2); i++ {
			out = append(out, map[string]any{"image": "attachment:" + same[w.rng.IntN(len(same))].id, "caption": caption})
		}
		return out
	}
	w.next++
	ws, _, _ := strings.Cut(first.ticket, "-")
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:raise-pictures:%d", w.id, w.next), "kind": "technical",
		"question": fmt.Sprintf("Worker %d, request %d: which layout?", w.id, w.next),
		"options": []map[string]any{{"key": "A", "label": "One page", "trade_off": "Long", "images": pics("On a desktop")},
			{"key": "B", "label": "Steps", "trade_off": "More taps", "images": pics("On a phone")}},
		"recommendation": map[string]any{"option": "A", "reason": "Fewer taps."}, "addressee": "role:reviewer",
		"fields": map[string]any{"about": []string{first.ticket}}}
	res, code := s.answerKeyed(ctx, ses.c, "decision.raise", map[string]string{"ws": ws}, body)
	switch code {
	case "cancelled", "transport":
	case "":
		s.checked("attach.raise")
	default:
		// A picture was withdrawn or redacted since the read.
		s.want("decision.raise", sl, code, res, "invalid_reference")
		s.checked("attach.raise: " + code)
	}
	return code
}

// redact is lead's redaction of a recent picture (those decisions show,
// one time in two) or a recent note, planned and then applied; dev-1, a
// member, is refused.
func (s *soak) redact(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	var target map[string]any
	if w.rng.IntN(3) > 0 {
		where := "a.redacted_seq IS NULL"
		if w.rng.IntN(2) == 0 {
			where += " AND EXISTS (SELECT 1 FROM attachment_ref r WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = 'decision')"
		}
		rows := s.recentAttachments(true, where)
		if len(rows) == 0 {
			return ""
		}
		r := rows[w.rng.IntN(len(rows))]
		target = map[string]any{"ws": strings.SplitN(r.ticket, "-", 2)[0], "object": "attachment", "id": r.id, "field": "content"}
	} else {
		var ws, id string
		err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT k.key, e.id FROM entry e JOIN workspace k ON k.id = e.workspace_id
			WHERE e.type = 'note' ORDER BY e.created_seq DESC LIMIT 1 OFFSET ?`, w.rng.IntN(8)).Scan(&ws, &id)
		if err != nil {
			return ""
		}
		target = map[string]any{"ws": ws, "object": "entry", "id": id, "field": "body"}
	}
	ws := target["ws"].(string)
	delete(target, "ws")
	targets := []map[string]any{target}
	a := s.send(ctx, ses.c, "redaction.plan", map[string]string{"ws": ws}, map[string]any{"targets": targets})
	code := s.record("redaction.plan", "first", nil, &a)
	if sl.handle != leadHandle {
		if code != "cancelled" && code != "transport" {
			s.want("redaction.plan", sl, code, a.res, "access_required")
			s.checked("redaction.plan by a member: " + code)
		}
		return code
	}
	switch code {
	case "cancelled", "transport":
		return code
	case "":
	default:
		// Redacted already, by another of lead's sessions.
		s.want("redaction.plan", sl, code, a.res, "invalid_reference")
		s.checked("redaction.plan: " + code)
		return code
	}
	var plan api.RedactionPlanOut
	if !s.unmarshal("redaction.plan", a.res.Body, &plan) {
		return ""
	}
	w.next++
	res, code := s.answerKeyed(ctx, ses.c, "redaction.apply", map[string]string{"ws": ws}, map[string]any{
		"idempotency_key": fmt.Sprintf("w%d:redact:%d", w.id, w.next), "targets": targets, "reason": "The soak redacts it.",
		"as_of_seq": plan.AsOfSeq})
	switch code {
	case "cancelled", "transport":
	case "":
		s.checked("redaction.apply: " + target["object"].(string))
		if target["object"] == "attachment" {
			id := target["id"].(string)
			var key string
			var n int64
			if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT k.key, t.number FROM attachment a
				JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id JOIN workspace k ON k.id = a.workspace_id
				WHERE a.id = ?`, id).Scan(&key, &n); err == nil {
				g := s.send(context.Background(), ses.c, "attachment.content", map[string]string{"key": fmt.Sprintf("%s-%d", key, n), "id": id}, nil)
				if gc := s.record("attachment.content", "first", nil, &g); gc != "gone" && gc != "transport" && gc != "busy" {
					s.bad("attachment.content of %s after its redaction: %q, want gone", id, gc)
				}
			}
		}
	default:
		s.want("redaction.apply", sl, code, res, "invalid_reference")
		s.checked("redaction.apply: " + code)
	}
	return code
}

// ruleChange is lead's change of a word's rule: added when the word has
// no active rule, removed when it has; dev-1, a member, is refused.
func (s *soak) ruleChange(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	word := lintWords[w.rng.IntN(len(lintWords))]
	name := "soak-" + strings.TrimPrefix(word, "zq-")
	var id string
	var version int64
	err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT r.id, r.version FROM lint_rule r JOIN workspace k ON k.id = r.workspace_id
		WHERE k.key = ? AND r.rule = ? AND r.state = 'active'`, ws, name).Scan(&id, &version)
	w.next++
	key := fmt.Sprintf("w%d:rule:%d", w.id, w.next)
	var res *client.Response
	var code, op string
	if err != nil {
		op = "lint_rule.add"
		res, code = s.answerKeyed(ctx, ses.c, op, map[string]string{"ws": ws}, map[string]any{"idempotency_key": key, "rule": name,
			"kind": "literal", "pattern": word, "reason": "The soak's word."})
	} else {
		op = "lint_rule.remove"
		res, code = s.answerKeyed(ctx, ses.c, op, map[string]string{"ws": ws, "id": id}, map[string]any{"idempotency_key": key,
			"expected_version": version, "reason": "The soak lets it pass again."})
	}
	switch {
	case code == "cancelled" || code == "transport":
	case sl.handle != leadHandle:
		s.want(op, sl, code, res, "access_required")
		s.checked(op + " by a member: " + code)
	case code == "":
		s.checked(op)
	case op == "lint_rule.add":
		// Another of lead's sessions added it first.
		s.want(op, sl, code, res, "validation_failed")
		s.checked(op + ": " + code)
	default:
		// Another of lead's sessions removed it first.
		s.want(op, sl, code, res, "version_conflict", "validation_failed")
		s.checked(op + ": " + code)
	}
	return code
}

// The checks each round runs: the attachment group always, the
// attachment_ref rescan every 20 rounds (and in every full check).
func (s *soak) attachChecks(round int) []check.Check {
	var out []check.Check
	for _, c := range s.app.Checks() {
		if c.Group == "attachment" || c.Group == check.GroupAttachmentRefs && round%20 == 0 {
			out = append(out, c)
		}
	}
	return out
}

// checkAttachments runs the round's attachment checks, and the soak's own.
func (s *soak) checkAttachments(ctx context.Context, q queryer, round int) []error {
	var errs []error
	if err := check.Run(ctx, q, s.attachChecks(round)); err != nil {
		errs = append(errs, fmt.Errorf("attachments: %w", err))
	}
	count := func(what, query string, args ...any) {
		var n int64
		if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", what, err))
		} else if n > 0 {
			errs = append(errs, fmt.Errorf("%s: %d", what, n))
		}
	}
	count("references to an attachment withdrawn, or redacted before the citing write",
		`SELECT COUNT(*) FROM attachment_ref r JOIN attachment a ON a.workspace_id = r.workspace_id AND a.id = r.attachment_id
		 WHERE a.withdrawn_seq IS NOT NULL OR (a.redacted_seq IS NOT NULL AND r.seq > a.redacted_seq)`)
	count("blobs sharing a workspace and hash",
		`SELECT COUNT(*) FROM (SELECT workspace_id, sha256 FROM blob GROUP BY workspace_id, sha256 HAVING COUNT(*) > 1) d`)
	// No word was written while its rule was active: each rule's window
	// runs from its lint_rule.added to its removal.
	rows, err := q.QueryContext(ctx, `SELECT r.workspace_id, r.pattern, e.seq, COALESCE(r.removed_seq, 0) FROM lint_rule r
		JOIN event e ON e.workspace_id = r.workspace_id AND e.object_id = r.id AND e.type = 'lint_rule.added' WHERE r.rule LIKE 'soak-%'`)
	if err != nil {
		return append(errs, err)
	}
	type window struct {
		ws          int64
		word        string
		from, until int64
	}
	var windows []window
	for rows.Next() {
		var x window
		if err := rows.Scan(&x.ws, &x.word, &x.from, &x.until); err != nil {
			rows.Close()
			return append(errs, err)
		}
		windows = append(windows, x)
	}
	rows.Close()
	s.at.mu.Lock()
	words := make(map[string]string, len(s.at.words))
	for id, word := range s.at.words {
		words[id] = word
	}
	s.at.mu.Unlock()
	for _, x := range windows {
		during := "created_seq > ?"
		args := []any{x.ws, "%" + x.word + "%", x.from}
		if x.until > 0 {
			during += " AND created_seq < ?"
			args = append(args, x.until)
		}
		count(fmt.Sprintf("notes holding %s written while its rule was active", x.word),
			`SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND body LIKE ? AND `+during, args...)
		ids := []any{x.ws, x.from}
		var marks []string
		for id, word := range words {
			if word == x.word {
				ids = append(ids, id)
				marks = append(marks, "?")
			}
		}
		if len(marks) == 0 {
			continue
		}
		upTo := ""
		if x.until > 0 {
			upTo = " AND created_seq < " + fmt.Sprint(x.until)
		}
		count(fmt.Sprintf("logs holding %s uploaded while its rule was active", x.word),
			`SELECT COUNT(*) FROM attachment WHERE workspace_id = ? AND created_seq > ?`+upTo+` AND id IN (`+strings.Join(marks, ", ")+`)`, ids...)
	}
	return errs
}

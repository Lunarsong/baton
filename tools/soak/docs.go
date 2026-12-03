package main

// The design documents' part of the soak (design-docs plan, section 9):
// one document in PA that people save, and approve the agents' proposed
// edits to, while the agents propose edits and everyone comments on it;
// each round runs the documents' checks.

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"baton/internal/api"
	"baton/internal/check"
)

const (
	docsWS = "PA"
	// docChecksRan counts the rounds that ran the documents' checks; the
	// end wants every round's.
	docChecksRan = "docs: the document checks ran at a round"
)

// docsSoak is the documents part's world: the document, and the
// proposals the agents filed that no approval has settled yet, the newest
// last.
type docsSoak struct {
	doc       string
	mu        sync.Mutex
	proposals []string
}

func (d *docsSoak) add(key string) {
	d.mu.Lock()
	d.proposals = append(d.proposals, key)
	d.mu.Unlock()
}

// newest is the newest proposal not yet settled, or "".
func (d *docsSoak) newest() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.proposals) == 0 {
		return ""
	}
	return d.proposals[len(d.proposals)-1]
}

func (d *docsSoak) settle(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, k := range d.proposals {
		if k == key {
			d.proposals = append(d.proposals[:i], d.proposals[i+1:]...)
			return
		}
	}
}

// docText is the document's markdown, its third section saying receipt.
func docText(receipt string) string {
	return "# Soak design\n\nOne document everyone edits at once.\n\n## Flow\n\nPay as a guest.\n\n## Receipt\n\n" + receipt + "\n"
}

// docsBuild creates the document in PA as lead.
func (s *soak) docsBuild() {
	var ack api.DocAck
	res := s.call(s.lead.c, "doc.create", map[string]string{"ws": docsWS},
		map[string]any{"idempotency_key": "docs:create", "title": "Soak design", "text": docText("The receipt is sent by email.")}, http.StatusCreated)
	if !s.unmarshal("doc.create", res.Body, &ack) || ack.Doc == "" {
		fatal(fmt.Errorf("set-up: doc.create: no document in %s", res.Body))
	}
	s.docs = &docsSoak{doc: ack.Doc}
}

func (s *soak) docAt() map[string]string {
	return map[string]string{"ws": docsWS, "doc": s.docs.doc}
}

// docOp runs the documents' operations: a person's save, a person's
// approval of the newest proposal, an agent's proposal and anyone's
// comment. done is false for any other op.
func (s *soak) docOp(ctx context.Context, w *worker, ses session, op string) (string, bool) {
	switch op {
	case "doc.save":
		return s.docSave(ctx, w, ses), true
	case "doc.propose":
		return s.docPropose(ctx, w, ses), true
	case "doc.approve":
		return s.docApprove(ctx, w, ses), true
	case "doc.comment":
		return s.docComment(ctx, w, ses), true
	}
	return "", false
}

// docVersion is the document's version as ses reads it, or 0 with the
// read's code.
func (s *soak) docVersion(ctx context.Context, w *worker, ses session) (int64, string) {
	a := s.send(ctx, ses.c, "doc.read", s.docAt(), nil)
	if code := s.record("doc.read", "first", nil, &a); code != "" {
		if code != "cancelled" {
			s.want("doc.read", w.slot, code, a.res)
		}
		return 0, code
	}
	var out api.DocReadOut
	if !s.unmarshal("doc.read", a.res.Body, &out) {
		return 0, ""
	}
	return out.Version, ""
}

// docSave is a person's save of the version read; a save raced by
// another is refused version_conflict.
func (s *soak) docSave(ctx context.Context, w *worker, ses session) string {
	v, code := s.docVersion(ctx, w, ses)
	if v == 0 {
		return code
	}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:docsave:%d", w.id, w.next), "expected_version": v,
		"text": docText(fmt.Sprintf("Saved by %s on worker %d, edit %d.", w.slot.handle, w.id, w.next))}
	res, code := s.answerKeyed(ctx, ses.c, "doc.save", s.docAt(), body)
	switch code {
	case "":
		var ack api.DocAck
		if s.unmarshal("doc.save", res.Body, &ack) && ack.Version != v+1 {
			s.bad("doc.save on version %d answered version %d", v, ack.Version)
		}
		s.checked("doc.save: saved")
	case "version_conflict":
		s.checked("doc.save: raced another write")
	default:
		s.want("doc.save", w.slot, code, res, "version_conflict")
	}
	return code
}

// docPropose is an agent's proposed edit of section 3 from the version
// read.
func (s *soak) docPropose(ctx context.Context, w *worker, ses session) string {
	v, code := s.docVersion(ctx, w, ses)
	if v == 0 {
		return code
	}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:docpropose:%d", w.id, w.next), "read": v, "sections": []string{"h3"},
		"text": docText(fmt.Sprintf("Proposed by %s on worker %d, edit %d.", w.slot.handle, w.id, w.next)), "reason": "The receipt follows the latest answer."}
	res, code := s.answerKeyed(ctx, ses.c, "doc.propose", s.docAt(), body)
	switch code {
	case "":
		var out api.DocProposeOut
		if s.unmarshal("doc.propose", res.Body, &out) {
			s.docs.add(out.Proposal)
		}
		s.checked("doc.propose: filed")
	case "doc_changed":
		s.checked("doc.propose: section 3 changed since the version read")
	default:
		s.want("doc.propose", w.slot, code, res, "doc_changed")
	}
	return code
}

// docApprove is a person's approval of the newest proposal: its side by
// side through doc.approval, then doc.save with the proposal, the version
// it applies onto and its text, as the web's approval sends them.
func (s *soak) docApprove(ctx context.Context, w *worker, ses session) string {
	key := s.docs.newest()
	if key == "" {
		s.checked("doc.approve: no proposal waiting")
		return ""
	}
	at := s.docAt()
	at["proposal"] = key
	a := s.send(ctx, ses.c, "doc.approval", at, nil)
	code := s.record("doc.approval", "first", nil, &a)
	switch code {
	case "":
	case "request_closed":
		s.docs.settle(key)
		s.checked("doc.approve: settled before the side by side")
		return code
	default:
		if code != "cancelled" {
			s.want("doc.approval", w.slot, code, a.res, "request_closed")
		}
		return code
	}
	var side api.DocApprovalOut
	if !s.unmarshal("doc.approval", a.res.Body, &side) {
		return ""
	}
	if side.Refused != nil {
		s.docs.settle(key)
		s.checked("doc.approve: the side by side answers " + side.Refused.Code)
		return side.Refused.Code
	}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:docapprove:%d", w.id, w.next), "proposal": key,
		"expected_version": side.Version, "text": side.Text}
	res, code := s.answerKeyed(ctx, ses.c, "doc.save", s.docAt(), body)
	switch code {
	case "":
		s.docs.settle(key)
		s.checked("doc.approve: approved")
	case "version_conflict", "doc_changed":
		s.checked("doc.approve: raced another write")
	case "request_closed":
		s.docs.settle(key)
		s.checked("doc.approve: settled by another approval")
	default:
		s.want("doc.save", w.slot, code, res, "version_conflict", "doc_changed", "request_closed")
	}
	return code
}

// docComment is a comment on section 3, every other one naming an agent.
func (s *soak) docComment(ctx context.Context, w *worker, ses session) string {
	w.next++
	text := fmt.Sprintf("The receipt line reads well, note %d.", w.next)
	if w.next%2 == 0 {
		text = fmt.Sprintf("@impl-1 the receipt line changed, note %d.", w.next)
	}
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:doccomment:%d", w.id, w.next), "section": "h3", "body": text}
	res, code := s.answerKeyed(ctx, ses.c, "doc.comment", s.docAt(), body)
	if code == "" {
		s.checked("doc.comment: added")
	} else {
		s.want("doc.comment", w.slot, code, res)
	}
	return code
}

// checkDocs runs the documents' checks (check.GroupDocs) at the round's
// snapshot, and counts the round.
func (s *soak) checkDocs(ctx context.Context, q queryer) []error {
	var checks []check.Check
	for _, c := range s.app.Checks() {
		if c.Group == check.GroupDocs {
			checks = append(checks, c)
		}
	}
	s.checked(docChecksRan)
	if len(checks) == 0 {
		return []error{fmt.Errorf("docs: the app has no document checks to run")}
	}
	if err := check.Run(ctx, q, checks); err != nil {
		return []error{err}
	}
	return nil
}

package redact_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	doctext "baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRedactDocument (R321; B1c1): a document's title, a version's text
// and note, a comment's body and an ask's note are redacted end to end,
// each with redaction.plan then redaction.apply, ticking each event the
// plan offers with what it needs. The title is its ticket's, carried by
// ticket.created and doc.created; link.added carries keys alone; doc.saved
// carries the note; doc.commented the body; doc.update_asked the ask's
// note; its row then reads the marker and its event the redaction. The insert-only triggers on
// document_version let the marker through, and afterwards no table holds
// any of the words: document_ref's names are rebuilt from the text as
// redacted (R335), so a code span naming a word leaves it nowhere, and an
// agent's doc.propose of the text has its stored body redacted too.
func TestRedactDocument(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pat := w.Human("pat", apitest.Member, apitest.PA)
		ws := apitest.P{"ws": apitest.PA}
		var arc api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "arc", "title": "Checkout"}).WantStatus(t, http.StatusCreated).JSON(t, &arc)
		const title, text, note, said, asked = "Zephyrquartz", "Quillbornhaven", "Marrowlacepoint", "Thistlegrovemark", "Brackenmoorvale"
		var doc api.DocAck
		lead.Call("doc.create", ws, body{"idempotency_key": "doc", "title": "Guest checkout for " + title,
			"text": "# Intro\nWhy guests leave.\n\n## Payment\nCard first.\n", "about": []string{arc.Ticket.Key}}).
			WantStatus(t, http.StatusCreated).JSON(t, &doc)
		docPath := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
		// An agent proposes version 2's text first, so a proposal's stored
		// body holds it too (R335).
		v2 := "# Intro\nWhy guests leave.\n\n## Payment\nCard first, then " + text + " for the address, as `docs/" + text + ".md` says.\n"
		var prop api.DocProposeOut
		w.Agent("plan-1", "box-l", "coordinator").Call("doc.propose", docPath, body{"idempotency_key": "propose", "read": 1,
			"sections": []string{"h2"}, "text": v2, "reason": "Name the address step."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
		lead.Call("doc.save", docPath, body{"expected_version": 1, "note": "Named " + note + " in the payment step.", "text": v2}).WantSuccess(t)
		var cm, quoting api.DocCommentOut
		pat.Call("doc.comment", docPath, body{"section": "h2", "body": "Ask " + said + " about the card step."}).
			WantStatus(t, http.StatusCreated).JSON(t, &cm)
		pat.Call("doc.comment", docPath, body{"section": "h1", "body": "Named " + note + " in the payment step"}).
			WantStatus(t, http.StatusCreated).JSON(t, &quoting)
		// An ask's note is in its row and its doc.update_asked.
		var ask api.DocAskOut
		lead.Call("doc.ask", docPath, body{"idempotency_key": "ask", "agent": "plan-1", "sections": []string{"h2"},
			"note": "Check " + asked + " before the card step."}).WantStatus(t, http.StatusCreated).JSON(t, &ask)
		for _, word := range []string{title, text, note, said, asked} {
			if got := tablesHolding(t, w, engine, word); len(got) == 0 {
				t.Fatalf("%s is nowhere before the redaction", word)
			}
		}
		var links int
		ctx := context.Background()
		if err := w.Store().R.QueryRowContext(ctx, `SELECT COUNT(*) FROM event WHERE type = 'link.added' AND payload LIKE ?`,
			"%"+doc.Doc+"%").Scan(&links); err != nil || links != 1 {
			t.Fatalf("%d link.added naming %s (%v), want 1", links, doc.Doc, err)
		}
		var version string
		if err := w.Store().R.QueryRowContext(ctx, `SELECT v.id FROM document_version v JOIN ticket t ON t.id = v.ticket_id
			WHERE t.number = ? AND v.number = 2`, strings.TrimPrefix(doc.Doc, "PA-")).Scan(&version); err != nil {
			t.Fatal(err)
		}
		// A version's note is carried by its document's doc.saved.
		var plan api.RedactionPlanOut
		noteTarget := body{"object": "document_version", "id": version, "field": "note"}
		lead.Call("redaction.plan", ws, body{"targets": []any{noteTarget}}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Rows != 1 || plan.Counts.Events != 1 {
			t.Errorf("the note's plan counts %+v; want its row and its doc.saved", plan.Counts)
		}
		for i, target := range []body{
			{"object": "document_comment", "id": quoting.ID, "field": "body"},
			{"object": "ticket", "id": doc.Doc, "field": "title"},
			{"object": "document_version", "id": version, "field": "text"},
			{"object": "document_comment", "id": cm.ID, "field": "body"},
			{"object": "document_ask", "id": ask.ID, "field": "note"},
		} {
			targets, seen := []any{target}, map[string]bool{}
			add := func(object, id, field string) {
				if k := object + " " + id + " " + field; !seen[k] {
					seen[k] = true
					targets = append(targets, body{"object": object, "id": id, "field": field})
				}
			}
			lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			events, noteNeeded := []int64{}, false
			for _, o := range plan.Occurrences {
				if strings.HasPrefix(o.Object, "document") && o.Ticket != doc.Doc {
					t.Errorf("the occurrence %s %s %s names ticket %q, want %s (R333)", o.Object, o.ID, o.Field, o.Ticket, doc.Doc)
				}
				if o.Seq == 0 {
					add(o.Object, o.ID, o.Field)
					continue
				}
				events = append(events, o.Seq)
				for _, n := range o.Needs {
					add(n.Object, n.ID, n.Field)
					noteNeeded = noteNeeded || o.Object == "document" && n.Object == "document_version" && n.ID == version && n.Field == "note"
				}
			}
			switch {
			case i == 0 && !noteNeeded:
				// The quoting comment's words are in doc.saved, whose
				// document's version still holds them.
				t.Errorf("the quoting comment's plan: %+v; want doc.saved among the occurrences, needing the version's note", plan.Occurrences)
			case i == 1 && plan.Counts.Events != 2:
				t.Errorf("the title's plan counts %+v; want ticket.created and doc.created", plan.Counts)
			case i == 4 && (plan.Counts.Rows != 1 || plan.Counts.Events != 1):
				t.Errorf("the ask's plan counts %+v; want its row and its doc.update_asked", plan.Counts)
			}
			lead.Call("redaction.apply", ws, body{"targets": targets, "events": events, "reason": "a code name", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": "r:" + string(rune('a'+i))}).WantStatus(t, http.StatusCreated)
		}
		for _, word := range []string{title, text, note, said, asked} {
			if got := tablesHolding(t, w, engine, word); len(got) > 0 {
				t.Errorf("%s is still in %v", word, got)
			}
		}
		var askNote, askEvent string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT note FROM document_ask WHERE id = ?", ask.ID).Scan(&askNote); err != nil ||
			!strings.HasPrefix(askNote, "redacted by ") {
			t.Errorf("ask %s's note reads %q (%v), want the marker", ask.ID, askNote, err)
		}
		if err := w.Store().R.QueryRowContext(ctx, "SELECT payload FROM event WHERE type = 'doc.update_asked' AND seq = ?", ask.EventSeq).
			Scan(&askEvent); err != nil || !strings.Contains(askEvent, `"redacted_by"`) {
			t.Errorf("doc.update_asked reads %s (%v), want the redaction's payload", askEvent, err)
		}
		var stored string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT body FROM proposal WHERE number = ?", strings.TrimPrefix(prop.Proposal, "PA-P")).
			Scan(&stored); err != nil || !strings.Contains(stored, "redacted by ") {
			t.Errorf("proposal %s's stored body reads %q (%v), want the version's redaction in it", prop.Proposal, stored, err)
		}
		var read api.DocReadOut
		lead.Call("doc.read", docPath, nil).WantSuccess(t).JSON(t, &read)
		if !strings.HasPrefix(read.Title, "redacted by ") {
			t.Errorf("the document's title reads %q, want the marker", read.Title)
		}
		// The redacted version reads (R335): its first section the marker,
		// and no name left from the text it replaced.
		read = api.DocReadOut{}
		lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc.Doc, "section": "h1"}, nil).WantSuccess(t).JSON(t, &read)
		if !strings.HasPrefix(read.Text, "redacted by ") || len(read.Names) > 0 {
			t.Errorf("the redacted version's first section reads %q with names %+v, want the marker alone", read.Text, read.Names)
		}
		w.Check(t)
	})
}

// TestRedactLongDocument: a document's text of the most bytes one may have,
// in a version, in an agent's proposal of it, in the proposal's event and
// in a stored response, is found in each and redacted like a short one: no
// search for it has a limit of its own below the document's. No operation
// answers a write with a text this long, so the test stores the response.
func TestRedactLongDocument(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		var arc api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "arc", "title": "Checkout"}).WantStatus(t, http.StatusCreated).JSON(t, &arc)
		var doc api.DocAck
		lead.Call("doc.create", ws, body{"idempotency_key": "doc", "title": "Guest checkout", "text": "# Intro\nWhy guests leave.\n",
			"about": []string{arc.Ticket.Key}}).WantStatus(t, http.StatusCreated).JSON(t, &doc)
		const word, sections = "Quillbornhaven", 16
		var long string
		names := []string{"h1"}
		for i := range sections {
			names = append(names, fmt.Sprintf("h%d", i+2))
			part := fmt.Sprintf("## Part %d\n", i+1) + strings.Repeat("A \"guest\" pays <5% & more\u2028at the_desk\t\\ "+word+".\r\n", 200)
			long += part + strings.Repeat("x", doctext.MaxVersionBytes/sections-len(part)-1) + "\n"
		}
		docPath := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
		w.Agent("plan-1", "box-l", "coordinator").Call("doc.propose", docPath, body{"idempotency_key": "propose", "read": 1,
			"sections": names, "text": long, "reason": "The whole flow."}).WantStatus(t, http.StatusCreated)
		lead.Call("doc.save", docPath, body{"expected_version": 1, "note": "The whole flow.", "text": long}).WantSuccess(t)
		ctx := context.Background()
		var version string
		var size int
		if err := w.Store().R.QueryRowContext(ctx, "SELECT id, OCTET_LENGTH(text) FROM document_version WHERE number = 2").Scan(&version, &size); err != nil ||
			size != doctext.MaxVersionBytes {
			t.Fatalf("version 2 holds %d bytes (%v), want the most, %d", size, err, doctext.MaxVersionBytes)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE idempotency SET response_body = ? WHERE key = 'propose'",
			string(canon.MustMarshal(body{"text": long}))); err != nil {
			t.Fatal(err)
		}
		targets := []any{body{"object": "document_version", "id": version, "field": "text"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var inRow, inEvent int
		for _, o := range plan.Occurrences {
			if o.Seq != 0 {
				inEvent++
				continue
			}
			inRow++
			targets = append(targets, body{"object": o.Object, "id": o.ID, "field": o.Field})
		}
		if inRow != 1 || inEvent != 1 || plan.Counts.Responses != 1 {
			t.Errorf("the plan finds %d rows, %d events and %d responses, want the proposal, its event and the stored response", inRow, inEvent, plan.Counts.Responses)
		}
		// The proposal's event goes with the proposal, not ticked.
		lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Events != 1 {
			t.Errorf("the plan of the version and the proposal counts %+v, want the proposal's event", plan.Counts)
		}
		lead.Call("redaction.apply", ws, body{"targets": targets, "reason": "a code name", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "long"}).WantStatus(t, http.StatusCreated)
		if got := tablesHolding(t, w, engine, word); len(got) > 0 {
			t.Errorf("%s is still in %v", word, got)
		}
		w.Check(t)
	})
}

// TestExportNamesRedacted (R340): a document cites five pictures, the
// first two one file's bytes. Redacting receipt.png's content marks the
// bytes of both redacted and names both by the marker; redacting
// plan.txt's name leaves its bytes; draft.txt's bytes are marked redacted
// with its name left, as a redaction's content leaves an attachment when
// its file-name guard is off. doc.export names each of the four
// redacted, never by its original name, and notes.txt by its own.
func TestExportNamesRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ws := apitest.P{"ws": apitest.PA}
		var doc api.DocAck
		lead.Call("doc.create", ws, body{"idempotency_key": "x:doc", "title": "Receipt design", "text": "# Receipt\n\nPictures follow.\n"}).
			WantStatus(t, http.StatusCreated).JSON(t, &doc)
		names := []string{"receipt.png", "receipt-copy.png", "plan.txt", "draft.txt", "notes.txt"}
		ids := map[string]string{}
		text := "# Receipt\n\n"
		for i, f := range []struct {
			name string
			data []byte
		}{{names[0], tinyPNG(t)}, {names[1], tinyPNG(t)}, {names[2], []byte("plan\n")}, {names[3], []byte("draft\n")}, {names[4], []byte("totals first\n")}} {
			var up api.AttachmentUploadOut
			lead.Upload(doc.Doc, f.name, f.data, apitest.UploadForm{IdempotencyKey: "x:up" + string(rune('a'+i))}).
				WantStatus(t, http.StatusCreated).JSON(t, &up)
			ids[f.name] = up.Attachment.ID
			text += "![p](attachment:" + up.Attachment.ID + ")\n"
		}
		lead.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": doc.Doc}, body{"expected_version": 1, "text": text}).WantSuccess(t)
		targets := []any{body{"object": "attachment", "id": ids["receipt.png"], "field": "content"},
			body{"object": "attachment", "id": ids["plan.txt"], "field": "filename"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		lead.Call("redaction.apply", ws, body{"targets": targets, "reason": "a card number", "as_of_seq": plan.AsOfSeq}).
			WantStatus(t, http.StatusCreated)
		w.Check(t)
		w.RedactAttachmentRow(t, ids["draft.txt"])
		var ex api.DocExportOut
		lead.Call("doc.export", apitest.P{"ws": apitest.PA, "doc": doc.Doc}, nil).WantSuccess(t).JSON(t, &ex)
		want := []api.DocPicture{{Name: "redacted"}, {Name: "redacted-2"}, {Name: "redacted-3"}, {Name: "redacted-4"}, {Name: "notes.txt"}}
		for i := range want {
			want[i].Attachment = ids[names[i]]
		}
		if !slices.Equal(ex.Pictures, want) {
			t.Errorf("doc.export's pictures %+v, want %+v", ex.Pictures, want)
		}
	})
}

package ticket_test

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// picturePNG is a small picture of one shade.
func picturePNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{shade, uint8(x * 12), uint8(y * 20), 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// pictures reads an arc's pictures as c.
func (w *world) pictures(c *apitest.Client, key string) api.TicketPicturesOut {
	w.t.Helper()
	var out api.TicketPicturesOut
	c.Call("ticket.pictures", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// TestArcPicturesLeavePages (R400; guard arc_pictures_no_page): a page
// cited in a step's detail shows its card on the arc's Pages line, not
// among its pictures, so pictures_count and ticket.pictures leave it out,
// with its ref, and a step citing only a page is no group.
func TestArcPicturesLeavePages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Customers can split a refund across cards"})
		plan := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "attach"))
		var pic, page api.AttachmentUploadOut
		plan.Upload(arc, "receipt.png", picturePNG(t, 90), apitest.UploadForm{IdempotencyKey: "u:png"}).WantStatus(t, http.StatusCreated).JSON(t, &pic)
		var z bytes.Buffer
		zw := zip.NewWriter(&z)
		f, err := zw.Create("index.html")
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("<!doctype html><title>Checkout</title><h1>Checkout</h1>\n"))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		plan.Upload(arc, "checkout.zip", z.Bytes(), apitest.UploadForm{IdempotencyKey: "u:page", Kind: api.AttachmentPage}).
			WantStatus(t, http.StatusCreated).JSON(t, &page)
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "The receipt lists each card's part", "done_when": "A receipt shows each card",
			"detail": "![The receipt](attachment:" + pic.Attachment.ID + ")\n\n![Checkout](attachment:" + page.Attachment.ID + ")"}).WantStatus(t, http.StatusCreated)
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "Checkout splits a refund", "done_when": "The split shows",
			"detail": "Try it: ![Checkout](attachment:" + page.Attachment.ID + ")"}).WantStatus(t, http.StatusCreated)
		if plain, current := w.picturesCount(arc); plain != 1 || current != 1 {
			t.Errorf("pictures_count %d, with view=current %d; want 1, the step's picture without the page", plain, current)
		}
		got := w.pictures(w.lead, arc)
		if got.Count != 1 || len(got.Steps) != 1 || len(got.Steps[0].Pictures) != 1 || got.Steps[0].Pictures[0].Image != "attachment:"+pic.Attachment.ID ||
			len(got.Refs) != 1 || got.Refs[0].ID != pic.Attachment.ID {
			t.Errorf("count %d, steps %+v, %d refs; want the picture alone", got.Count, got.Steps, len(got.Refs))
		}
		w.Check(t)
	})
}

// picturesCount is ticket.get's pictures_count in both views.
func (w *world) picturesCount(key string) (plain, current int) {
	w.t.Helper()
	return w.get(w.lead, key, nil).PicturesCount, w.get(w.lead, key, url.Values{"view": {"current"}, "full": {"true"}}).PicturesCount
}

// TestArcPictures (BAT-148): an arc's pictures field holds up to 12 of
// its own pictures, each with a caption of at most 60 characters and up
// to 9 callouts at points in percent with labels of at most 60
// characters; the planner (write on the arc) and a person at the arcs
// permission's edit set it, a person below edit is refused; ticket.get
// counts the arc's pictures and its steps' pictures and diagrams, and
// ticket.pictures reads them grouped with each attachment's details,
// within its budget. Each picture is recorded where it is used, and the
// integrity check's rescan agrees.
func TestArcPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Customers can split a refund across cards"})
		other := w.create(w.lead, apitest.PA, body{"title": "Search"})
		plan := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "attach"))
		upload := func(key, name string, shade uint8) string {
			var up api.AttachmentUploadOut
			plan.Upload(key, name, picturePNG(t, shade), apitest.UploadForm{IdempotencyKey: "u:" + name}).WantStatus(t, http.StatusCreated).JSON(t, &up)
			return up.Attachment.ID
		}
		form, receipt, phone, elsewhere := upload(arc, "form.png", 10), upload(arc, "receipt.png", 90), upload(arc, "phone.png", 170), upload(other, "search.png", 250)
		pic := func(id, caption string, callouts ...any) body {
			b := body{"image": "attachment:" + id, "caption": caption}
			if len(callouts) > 0 {
				b["callouts"] = callouts
			}
			return b
		}
		callout := func(x, y float64, label string) body { return body{"x": x, "y": y, "label": label} }
		set := func(c *apitest.Client, key string, pictures any) *apitest.Response {
			return w.update(c, key, body{"fields": body{"pictures": pictures}})
		}

		// Each cap, the shape and the arc's own attachments.
		thirteen := make([]any, 13)
		for i := range thirteen {
			thirteen[i] = pic(form, "A picture")
		}
		ten := make([]any, 10)
		for i := range ten {
			ten[i] = callout(10, 10, "A point")
		}
		for _, c := range []struct {
			what     string
			pictures any
			status   int
			code     string
		}{
			{"13 pictures", thirteen, http.StatusBadRequest, problem.CodeValidationFailed},
			{"a caption of 61 characters", []any{pic(form, strings.Repeat("é", 61))}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"10 callouts", []any{pic(form, "Form", ten...)}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"a point past 100", []any{pic(form, "Form", callout(101, 5, "Off the edge"))}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"a point between whole percents", []any{pic(form, "Form", callout(87, 29.8, "Between"))}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"a label of 61 characters", []any{pic(form, "Form", callout(5, 5, strings.Repeat("a", 61)))}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"a field of no picture", []any{body{"image": "attachment:" + form, "alt": "Form"}}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"an address", []any{body{"image": "https://example.com/a.png"}}, http.StatusBadRequest, problem.CodeValidationFailed},
			{"another ticket's attachment", []any{pic(elsewhere, "Search")}, http.StatusUnprocessableEntity, problem.CodeInvalidReference},
		} {
			v := w.version(arc)
			refusedOn(t, c.what, set(plan, arc, c.pictures), c.status, c.code, "fields.pictures")
			w.wantUnchanged(arc, v)
		}
		refusedOn(t, "pictures on a ticket", set(w.lead, other, []any{pic(elsewhere, "Search")}), http.StatusUnprocessableEntity,
			problem.CodeInvalidReference, "fields.pictures")
		refusedOn(t, "pictures at creation", w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA},
			body{"type": "arc", "title": "Search, faster", "fields": body{"pictures": []any{}}}), http.StatusBadRequest, problem.CodeValidationFailed, "fields.pictures")

		// ticket.update alone sets them: a move and a proposed move that
		// carry them are refused, naming ticket.update (R378).
		proposer := w.Agent("prop-1", "box-r", "planner", apitest.WithScopes("read", "write", "propose"))
		one := body{"pictures": []any{pic(form, "Form")}}
		v := w.version(arc)
		for _, c := range []struct {
			what, field string
			r           *apitest.Response
		}{
			{"a move", "fields.pictures", w.try(w.lead, arc, "to-shape", body{"fields": one})},
			{"a proposed move", "body.fields.pictures", proposer.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "p:pictures",
				"operation": "ticket.transition", "params": body{"key": arc}, "reason": "Shape it with its pictures.",
				"body": body{"to": "to-shape", "expected_version": v, "fields": one}})},
		} {
			p := c.r.WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != c.field || !strings.Contains(p.Fix, "ticket.update (PATCH /v1/tickets/"+arc+")") {
				t.Errorf("pictures on %s: field %q, fix %q; want %s and a fix naming ticket.update", c.what, p.Field, p.Fix, c.field)
			}
		}
		w.wantUnchanged(arc, v)

		// A person below the arcs permission's edit is refused; one at
		// edit and the planner set it.
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "")
		set(dev, arc, []any{pic(form, "Form")}).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		w.setArcs("dev-1", "edit")
		set(dev, arc, []any{pic(receipt, "The receipt")}).WantStatus(t, http.StatusOK)
		result := []any{
			pic(form, "Support’s refund form", callout(87, 30, "Each card’s part, at most what it paid"), callout(13, 61, "The form checks that the parts add up")),
			pic(receipt, "The customer’s receipt"),
			pic(phone, "The refund form on a phone"),
		}
		set(plan, arc, result).WantStatus(t, http.StatusOK)
		if got, _ := w.get(w.lead, arc, nil).Ticket.Fields["pictures"].([]any); len(got) != 3 {
			t.Errorf("ticket.get's fields.pictures: %v; want the 3 set", got)
		}

		// A step's detail cites a picture and a diagram; a step without
		// either is no group.
		var step api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "The customer's receipt lists every card's part", "done_when": "A receipt shows each card",
			"detail": "The receipt:\n\n![The receipt on a phone](attachment:" + phone + ")\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\nQuoted: `![x](attachment:" + form + ")`"}).
			WantStatus(t, http.StatusCreated).JSON(t, &step)
		w.planItem(arc, "Support can split a refund", "Support splits a refund across two cards")
		if plain, current := w.picturesCount(arc); plain != 5 || current != 5 {
			t.Errorf("pictures_count %d, with view=current %d; want 5: 3 of the result, the step's picture and its diagram", plain, current)
		}
		if plain, current := w.picturesCount(other); plain != 0 || current != 0 {
			t.Errorf("a ticket's pictures_count %d, %d; want none", plain, current)
		}
		got := w.pictures(w.lead, arc)
		if len(got.Result) != 3 || got.Result[0].Caption != "Support’s refund form" || len(got.Result[0].Callouts) != 2 || got.Result[0].Callouts[0].X != 87 {
			t.Errorf("the result %+v", got.Result)
		}
		if len(got.Steps) != 1 || got.Steps[0].Item != step.Item.ID || len(got.Steps[0].Pictures) != 1 ||
			got.Steps[0].Pictures[0].Image != "attachment:"+phone || got.Steps[0].Pictures[0].Caption != "The receipt on a phone" ||
			len(got.Steps[0].Diagrams) != 1 || got.Steps[0].Diagrams[0] != "flowchart LR\n  A --> B\n" {
			t.Errorf("the steps %+v", got.Steps)
		}
		if got.Count != 5 || len(got.Refs) != 3 || got.Refs[0].ID != form || got.Refs[0].Attached == nil {
			t.Errorf("count %d, refs %+v; want 5 and the 3 pictures whole", got.Count, got.Refs)
		}

		// Each picture of the result is recorded where it is used, and
		// the rescan agrees; a shorter list leaves no row behind.
		var a api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": arc, "id": phone}, nil).WantStatus(t, http.StatusOK).JSON(t, &a)
		if c := a.Attachment.Cited; len(c) != 1 || c[0].Object != "ticket" || c[0].Place != "pictures[2]" {
			t.Errorf("the phone picture is cited at %+v; want once, in the arc's pictures[2]", c)
		}
		if err := check.AttachmentRefs(context.Background(), w.Store().W); err != nil {
			t.Errorf("the rescan after the pictures: %v", err)
		}
		// The Gallery's Used in names the place in words (R378).
		var list api.AttachmentListOut
		w.lead.Call("attachment.list", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		for _, r := range list.Attachments {
			if r.ID == phone && r.UsedIn != "the arc's pictures" {
				t.Errorf("the phone picture's used_in %q; want the arc's pictures", r.UsedIn)
			}
		}
		set(plan, arc, result[:1]).WantStatus(t, http.StatusOK)
		w.lead.Call("attachment.get", apitest.P{"key": arc, "id": phone}, nil).WantStatus(t, http.StatusOK).JSON(t, &a)
		if a.Attachment.CitedCount != 0 {
			t.Errorf("the phone picture after the list shrank is cited %d times; want 0", a.Attachment.CitedCount)
		}
		if err := check.AttachmentRefs(context.Background(), w.Store().W); err != nil {
			t.Errorf("the rescan after the shorter list: %v", err)
		}

		// A diagram's fence in any case counts and shows, as the web draws
		// it; a picture whose image is no attachment counts for nothing,
		// and a step showing only that is no group (29f review F2, F5).
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "Support sees why a refund failed", "done_when": "The reason shows",
			"detail": "```Mermaid\nflowchart LR\n  Failed --> Shown\n```\n\n![Gone](attachment:at_00000000000000000000000000)"}).
			WantStatus(t, http.StatusCreated)
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "A refund names its cards", "done_when": "Each card shows",
			"detail": "![Gone](attachment:at_00000000000000000000000000)"}).WantStatus(t, http.StatusCreated)
		if plain, current := w.picturesCount(arc); plain != 4 || current != 4 {
			t.Errorf("pictures_count %d, with view=current %d; want 4: the result's 1, the step's picture and diagram, and the Mermaid diagram", plain, current)
		}
		got = w.pictures(w.lead, arc)
		if got.Count != 4 || len(got.Steps) != 2 || len(got.Steps[1].Pictures) != 0 || len(got.Steps[1].Diagrams) != 1 {
			t.Errorf("count %d, steps %+v; want 4, and the Mermaid step's diagram alone beside the first step", got.Count, got.Steps)
		}

		// The read keeps its budget: steps past it are cut whole, from
		// the end, and counted; the count stays whole.
		big := "```mermaid\nflowchart LR\n" + strings.Repeat("  Requested --> Split --> Sent --> Declined --> Retried\n", 70) + "```\n"
		for i := 0; i < 16; i++ {
			w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "A large diagram, part " + strings.Repeat("I", i+1), "done_when": "It draws", "detail": big}).
				WantStatus(t, http.StatusCreated)
		}
		got = w.pictures(w.lead, arc)
		if got.Count != 1+2+1+16 || got.OmittedSteps == 0 || len(got.Steps)+got.OmittedSteps != 18 || got.Steps[0].Item != step.Item.ID {
			t.Errorf("over the budget: count %d, %d steps, %d omitted", got.Count, len(got.Steps), got.OmittedSteps)
		}
		if n := core.EncodedLen(got); n > api.TicketPicturesBudget {
			t.Errorf("the read is %d bytes as sent; its budget is %d", n, api.TicketPicturesBudget)
		}

		// While the planner holds the arc, a person at edit sets its
		// pictures; another agent with write needs the arc's claim, and
		// the holder sets them (R378).
		w.setState(arc, "shaping")
		plan.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		set(dev, arc, []any{pic(receipt, "The receipt")}).WantStatus(t, http.StatusOK)
		helper := w.Agent("plan-2", "box-q", "planner", apitest.WithScopes("read", "write", "attach"))
		for _, c := range []*apitest.Client{helper, plan} {
			r := c.Call("ticket.update", apitest.P{"key": arc}, body{"expected_version": w.version(arc), "fields": body{"pictures": result}})
			if c == helper {
				r.WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
			} else {
				r.WantStatus(t, http.StatusOK)
			}
		}
	})
}

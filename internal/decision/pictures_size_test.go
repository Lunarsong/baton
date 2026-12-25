package decision_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestGoldenSizes4Pictures holds decisions with pictures to their budgets
// at the write limits (slice 4 plan, section 5; R156), in the four
// scripts: six options with eight captioned pictures each, alt text of 300
// characters, four looks with pictures, eight pictures in the context, an
// answer with four, each a distinct attachment of the widest size. The
// card stays within 8 KB, its question and options whole, cutting pictures
// before any text (card_pictures_fit); decision.get carries every picture
// and its refs, and its size is recorded (decision_pictures_fit). With its
// labels and captions redacted by the longest marker, a card with four
// looks still fits, its options kept. A card below the limits keeps its
// pictures and their captions.
func TestGoldenSizes4Pictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) {
				z := newSizes2b(t, engine, s)
				home := z.tickets[0]
				picture := func() string { return z.InsertAttachment(t, home, "image/webp", 50000000, 1, apitest.LeadHandle) }
				pictures := func(tag string, n int) []body {
					var out []body
					for j := 0; j < n; j++ {
						out = append(out, body{"image": "attachment:" + picture(), "caption": s.text(fmt.Sprintf("%s%d ", tag, j), api.DecisionCaptionMax),
							"alt": s.text("alt ", api.DecisionAltMax)})
					}
					return out
				}
				options := func() []any {
					opts := z.options()
					for i := range opts {
						opts[i].(body)["images"] = pictures(fmt.Sprintf("O%d", i), api.DecisionOptionImagesMax)
					}
					return opts
				}
				looks := func() []any {
					var l []any
					for i := 0; i < api.DecisionLooksMax; i++ {
						l = append(l, body{"url": "https://design.example.org/" + strings.Repeat(fmt.Sprint(i), 1000-len("https://design.example.org/")),
							"label": s.text(fmt.Sprintf("L%d ", i), 80), "why": s.text(fmt.Sprintf("W%d ", i), api.DecisionLookWhyMax), "kind": "pull_request", "image": "attachment:" + picture()})
					}
					return l
				}
				context := func() string {
					var b strings.Builder
					for i := 0; i < api.DecisionContextImagesMax; i++ {
						b.WriteString("![a](attachment:" + picture() + ")")
					}
					return b.String() + s.bytes(" C ", api.DecisionTextMax-b.Len())
				}
				raise := func(more body) string {
					t.Helper()
					b := body{"about": z.tickets, "context": context()}
					for k, v := range more {
						b[k] = v
					}
					resp := z.raiseAtWith(z.impl, z.kindA, "role:"+long("v"), z.tickets, b, options())
					return raiseKey(t, resp, z)
				}
				type shape struct{ name, key string }
				shapes := []shape{
					{"open, no looks", raise(nil)},
					{"open, 4 looks", raise(body{"looks": looks()})},
				}
				for _, withLooks := range []bool{false, true} {
					more := body{"default": nil}
					name := "answered, no looks"
					if withLooks {
						more["looks"], name = looks(), "answered, 4 looks"
					}
					b := body{"about": z.tickets, "context": context()}
					for k, v := range more {
						b[k] = v
					}
					k := raiseKey(t, z.raiseAtWith(z.impl, z.kindA, "role:"+long("v"), nil, b, options()), z)
					z.answerAt(z.rev, k, body{"kind": "change", "requests_ratification": true,
						"images": pictures("A", api.DecisionAnswerImagesMax)}).WantStatus(t, http.StatusCreated)
					z.answerAt(z.lead, k, body{"kind": "ratify", "text": nil, "option": nil}).WantSuccess(t)
					shapes = append(shapes, shape{name, k})
				}
				for _, sh := range shapes {
					r := z.lead.CallQuery("decision.get", apitest.P{"key": sh.key}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK)
					var card api.DecisionGetOut
					r.JSON(t, &card)
					d := card.Decision
					shown := 0
					for _, o := range d.Options {
						shown += len(o.Images)
					}
					t.Logf("%s: card %d bytes; %d pictures shown on options, refs %d, omitted %v", sh.name, len(r.Body), shown, len(d.Refs), card.Omitted)
					if len(r.Body) > api.DecisionCardMax || card.UsedBytes != len(r.Body) {
						t.Errorf("%s: the card is %d bytes (used_bytes %d); the budget is %d", sh.name, len(r.Body), card.UsedBytes, api.DecisionCardMax)
					}
					// Pictures go before any text: once C1's overflow cut the
					// question or a label, no picture is left.
					textCut := d.Question != s.text("Q ", 300) || d.Options[5].Label != s.text("L5 ", 80)
					pictureLeft := shown > 0
					for _, l := range d.Looks {
						pictureLeft = pictureLeft || l.Image != ""
					}
					if a := d.EffectiveAnswer; a != nil {
						pictureLeft = pictureLeft || len(a.Images) > 0
					}
					// Why to look goes before a look does, and is counted for
					// the looks still here (R467).
					whys := 0
					for _, l := range d.Looks {
						if l.Why != "" {
							whys++
						}
					}
					if whys+card.Omitted["look_whys"] != len(d.Looks) || (d.LooksOmitted > 0 && whys > 0) {
						t.Errorf("%s: %d looks, %d with why, %d omitted; %v", sh.name, len(d.Looks), whys, d.LooksOmitted, card.Omitted)
					}
					if len(d.Looks) > 0 {
						t.Logf("%s: %d looks kept, %d with why", sh.name, len(d.Looks), whys)
					}
					if len(d.Options) != 6 || (textCut && pictureLeft) {
						t.Errorf("%s: text was cut while a picture stayed (%d options)", sh.name, len(d.Options))
					}
					if s.name == "latin" && textCut {
						t.Errorf("%s: in Latin the question or a label was cut", sh.name)
					}
					if len(d.Refs) > shown+len(d.Looks)+api.DecisionContextImagesMax+api.DecisionAnswerImagesMax {
						t.Errorf("%s: refs %d list more than the card shows", sh.name, len(d.Refs))
					}
					for _, o := range d.Options {
						if len(o.Images)+o.ImagesOmitted != api.DecisionOptionImagesMax {
							t.Errorf("%s: option %s shows %d and counts %d of 8", sh.name, o.Key, len(o.Images), o.ImagesOmitted)
						}
					}
					whole := z.lead.Call("decision.get", apitest.P{"key": sh.key}, nil).WantStatus(t, http.StatusOK)
					var full api.DecisionGetOut
					whole.JSON(t, &full)
					t.Logf("%s: decision.get %d bytes with %d refs", sh.name, len(whole.Body), len(full.Decision.Refs))
					want := 6*api.DecisionOptionImagesMax + api.DecisionContextImagesMax + len(full.Decision.Looks)
					if full.Decision.EffectiveAnswer != nil {
						want += api.DecisionAnswerImagesMax
					}
					if len(full.Decision.Refs) != want {
						t.Errorf("%s: decision.get lists %d refs, want %d", sh.name, len(full.Decision.Refs), want)
					}
					if strings.HasSuffix(sh.name, "4 looks") {
						z.markersFit(t, sh.name, sh.key)
					}
				}

				// Below the limits: two options with two pictures each keep
				// their pictures and captions.
				b := body{"about": []string{home}}
				opts := []any{
					body{"key": "A", "label": "One page", "images": []body{{"image": "attachment:" + picture(), "caption": "On a desktop"},
						{"image": "attachment:" + picture(), "caption": "On a phone"}}},
					body{"key": "B", "label": "Steps", "images": []body{{"image": "attachment:" + picture(), "caption": "On a desktop"},
						{"image": "attachment:" + picture(), "caption": "On a phone"}}},
				}
				k := raiseKey(t, z.impl.Call("decision.raise", apitest.P{"ws": z.ws}, body{"idempotency_key": z.key128("small"),
					"question": "Which layout?", "options": opts, "recommendation": body{"option": "A"}, "addressee": "role:" + long("v"),
					"kind": z.kindA, "fields": b}), z)
				var card api.DecisionGetOut
				z.lead.CallQuery("decision.get", apitest.P{"key": k}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
				for _, o := range card.Decision.Options {
					if len(o.Images) != 2 || o.Images[1].Caption != "On a phone" || o.ImagesOmitted != 0 {
						t.Errorf("a small card's option %s: %+v", o.Key, o)
					}
				}
			})
		}
	})
}

// markersFit redacts, with the longest marker, the decision's texts
// shorter than a marker can be at the write limits: every option's label,
// every look's label and the captions of the first options' pictures, 50
// targets. The card read again stays within its budget, every option
// kept, each label the marker or its first 80 bytes (slice 4 plan, section
// 5: a marker never grows a response past its budget).
func (z *sizes2b) markersFit(t *testing.T, name, key string) {
	t.Helper()
	var targets []any
	for i := 0; i < 6; i++ {
		targets = append(targets, body{"object": "decision", "id": key, "field": fmt.Sprintf("options[%d].label", i)})
	}
	for i := 0; i < api.DecisionLooksMax; i++ {
		targets = append(targets, body{"object": "decision", "id": key, "field": fmt.Sprintf("looks[%d].label", i)})
	}
	for i := 0; len(targets) < api.RedactionTargetsMax; i++ {
		targets = append(targets, body{"object": "decision", "id": key,
			"field": fmt.Sprintf("options[%d].images[%d].caption", i/api.DecisionOptionImagesMax, i%api.DecisionOptionImagesMax)})
	}
	var plan api.RedactionPlanOut
	z.lead.Call("redaction.plan", apitest.P{"ws": z.ws}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
	var applied api.RedactionApplyOut
	z.lead.Call("redaction.apply", apitest.P{"ws": z.ws}, body{"targets": targets, "reason": strings.Repeat("r", 200), "as_of_seq": plan.AsOfSeq}).
		WantStatus(t, http.StatusCreated).JSON(t, &applied)
	marker := applied.Redaction.Marker
	if len(marker) != api.RedactionMarkerMax {
		t.Errorf("%s: the marker is %d bytes, want the longest, %d", name, len(marker), api.RedactionMarkerMax)
	}
	r := z.lead.CallQuery("decision.get", apitest.P{"key": key}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK)
	var card api.DecisionGetOut
	r.JSON(t, &card)
	t.Logf("%s, redacted: card %d bytes; omitted %v", name, len(r.Body), card.Omitted)
	if len(r.Body) > api.DecisionCardMax || card.UsedBytes != len(r.Body) {
		t.Errorf("%s, redacted: the card is %d bytes (used_bytes %d); the budget is %d", name, len(r.Body), card.UsedBytes, api.DecisionCardMax)
	}
	if len(card.Decision.Options) != 6 {
		t.Fatalf("%s, redacted: %d options", name, len(card.Decision.Options))
	}
	// Each label is the marker, or its start where C1's overflow cuts every
	// label to 80 bytes, as it cuts any text: who redacted it and when
	// still show.
	for _, o := range card.Decision.Options {
		if !strings.HasPrefix(marker, strings.TrimSuffix(o.Label, "…")) || !strings.HasPrefix(o.Label, "redacted by "+apitest.LeadHandle+", ") ||
			(len(o.Label) < len(marker) && len(o.Label) < 80) {
			t.Errorf("%s, redacted: option %s's label is %q, not the marker or its first 80 bytes", name, o.Key, o.Label)
		}
	}
}

// raiseAtWith raises a request at its limits as raiseAt does, with the
// options given.
func (z *sizes2b) raiseAtWith(c *apitest.Client, kind, addressee string, blocks []string, more body, options []any) *apitest.Response {
	z.t.Helper()
	r := z.raiseAtBody(kind, addressee, blocks, more)
	r["options"] = options
	return c.Call("decision.raise", apitest.P{"ws": z.ws}, r)
}

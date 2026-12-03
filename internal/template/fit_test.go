package template_test

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/template"
	"baton/internal/testenv"
)

// templateScripts are the golden tests' four scripts (R14): Latin, a
// three-byte script, quote-heavy text with a control character, and a
// six-byte escape throughout.
var templateScripts = []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"escaped", "\"\\<&\x01"}, {"control", "\x01"}}

// fill is n characters: tag, then the script.
func fill(tag, script string, n int) string {
	r, f := []rune(tag), []rune(script)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// atLimits is a ticket template's version at every limit of its values in
// a script: a checklist field of TemplateChecklistMax items, the rest enum
// fields of TemplateValuesMax values, each doc, value, item, heading and
// hint at its limit, and TemplateSectionsMax sections.
func atLimits(script string) ([]api.TemplateField, []api.TemplateSection) {
	var fields []api.TemplateField
	for i := 0; i < api.TemplateFieldsMax; i++ {
		f := api.TemplateField{Name: fill(fmt.Sprintf("f%02d_", i), "x", 40), Type: "enum", Required: true, Immutable: true,
			WritableBy: "human", Doc: fill(fmt.Sprintf("d%02d ", i), script, api.TemplateDocMax)}
		if i == 0 {
			f.Type = api.FieldChecklist
			for j := 0; j < api.TemplateChecklistMax; j++ {
				f.Items = append(f.Items, api.TemplateItem{Text: fill(fmt.Sprintf("t%02d ", j), script, api.TemplateItemTextMax),
					DoneWhen: fill(fmt.Sprintf("w%02d ", j), script, api.TemplateDoneWhenMax)})
			}
		} else {
			for j := 0; j < api.TemplateValuesMax; j++ {
				f.Values = append(f.Values, fill(fmt.Sprintf("v%02d ", j), script, 40))
			}
		}
		fields = append(fields, f)
	}
	var sections []api.TemplateSection
	for i := 0; i < api.TemplateSectionsMax; i++ {
		sections = append(sections, api.TemplateSection{Heading: fill(fmt.Sprintf("h%d ", i), script, api.TemplateHeadingMax), Required: true,
			Hint: fill(fmt.Sprintf("n%d ", i), script, api.TemplateHintMax)})
	}
	return fields, sections
}

// shortTexts is atLimits with every doc, item, heading and hint a few
// characters long: the version a redaction grows most, each of them then
// the marker.
func shortTexts(script string) ([]api.TemplateField, []api.TemplateSection) {
	fields, sections := atLimits(script)
	for i := range fields {
		fields[i].Doc = fmt.Sprintf("d%d", i)
		for j := range fields[i].Items {
			fields[i].Items[j] = api.TemplateItem{Text: fmt.Sprintf("t%d", j), DoneWhen: fmt.Sprintf("w%d", j)}
		}
	}
	for i := range sections {
		sections[i] = api.TemplateSection{Heading: fmt.Sprintf("h%d", i), Required: true, Hint: fmt.Sprintf("n%d", i)}
	}
	return fields, sections
}

// editBody is template.edit's body for a version.
func editBody(key string, fields []api.TemplateField, sections []api.TemplateSection) body {
	return body{"idempotency_key": "fit:" + key, "target_kind": "ticket", "target": "bug", "fields": fields, "sections": sections,
		"activate": true}
}

// TestGoldenSizesTemplate holds template.get, which is never cut, within
// TemplateGetMax at the write limits, in the four scripts (R157; slice 4
// plan, section 5: template_fit): a version at every value's limit takes
// past TemplateBodyMax in each, and template.edit refuses it with 422
// template_invalid naming the limit; the same version cut to TemplateBodyMax is stored,
// and template.get is within 16 KB, before and after every doc, item,
// heading and hint is redacted with the longest marker, from a reason
// full of characters JSON escapes. An agent's proposal of the version at
// every limit is refused when proposed, with the same refusal (R158).
// Guards template_size, marker_sent and proposed_rules.
func TestGoldenSizesTemplate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		admin := w.Human(fill("ad", "x", 40), apitest.Admin, apitest.PA)
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		for si, s := range templateScripts {
			t.Run(s.name, func(t *testing.T) {
				key := fill(fmt.Sprintf("k%d-", si), "x", 40)
				fields, sections := atLimits(s.fill)
				full := template.VersionSize(fields, sections)

				// At every value's limit: refused, naming the limit.
				p := problemOf(t, admin.Call("template.edit", apitest.P{"ws": apitest.PA, "key": key}, editBody(key, fields, sections)).
					WantStatus(t, http.StatusUnprocessableEntity))
				if p.Code != "template_invalid" || !strings.Contains(p.Fix, fmt.Sprint(api.TemplateBodyMax)) {
					t.Errorf("at every limit (%d bytes counted): %s, fix %q", full, p.Code, p.Fix)
				}
				// An agent's proposal of it is refused when it is made, the
				// same way, through template.propose and proposal.create
				// alike (R158).
				propose := editBody(key, fields, sections)
				propose["idempotency_key"], propose["reason"] = "PA:template:"+key, "Every field we use."
				p = problemOf(t, coord.Call("template.propose", apitest.P{"ws": apitest.PA, "key": key}, propose).
					WantStatus(t, http.StatusUnprocessableEntity))
				if p.Code != "template_invalid" || !strings.Contains(p.Fix, fmt.Sprint(api.TemplateBodyMax)) || fieldsNamed(p) != "fields" {
					t.Errorf("template.propose at every limit: %s %q, fix %q", p.Code, fieldsNamed(p), p.Fix)
				}
				proposed := editBody(key, fields, sections)
				delete(proposed, "idempotency_key")
				p = problemOf(t, coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:create:" + key,
					"operation": "template.edit", "params": body{"key": key}, "body": proposed, "reason": "Every field we use."}).
					WantStatus(t, http.StatusUnprocessableEntity))
				if p.Code != "template_invalid" || !strings.Contains(p.Fix, fmt.Sprint(api.TemplateBodyMax)) || fieldsNamed(p) != "body.fields" {
					t.Errorf("proposal.create at every limit: %s %q, fix %q", p.Code, fieldsNamed(p), p.Fix)
				}

				for _, shape := range []struct {
					name string
					make func(string) ([]api.TemplateField, []api.TemplateSection)
				}{{"long texts", atLimits}, {"short texts", shortTexts}} {
					fields, sections := shape.make(s.fill)
					key := fill(fmt.Sprintf("k%d-%s-", si, shape.name[:1]), "x", 40)
					// Cut to the limit: values, then fields, from the last,
					// then items and sections.
					for template.VersionSize(fields, sections) > api.TemplateBodyMax {
						last := &fields[len(fields)-1]
						switch {
						case len(last.Values) > 1:
							last.Values = last.Values[:len(last.Values)-1]
						case len(fields) > 1:
							fields = fields[:len(fields)-1]
						case len(last.Items) > 1:
							last.Items = last.Items[:len(last.Items)-1]
						default:
							sections = sections[:len(sections)-1]
						}
					}
					cut := template.VersionSize(fields, sections)
					admin.Call("template.edit", apitest.P{"ws": apitest.PA, "key": key}, editBody(key, fields, sections)).WantStatus(t, http.StatusOK)
					var got api.TemplateGetOut
					r := admin.Call("template.get", apitest.P{"ws": apitest.PA, "key": key}, nil).WantStatus(t, http.StatusOK)
					r.JSON(t, &got)
					before := len(r.Body)
					if before > api.TemplateGetMax {
						t.Errorf("%s: template.get at the limit: %d bytes", shape.name, before)
					}

					// Every doc, item, heading and hint redacted, the marker
					// as long as it gets.
					var targets []any
					for i, f := range got.Template.Fields {
						targets = append(targets, body{"object": "template_version", "id": got.Template.ID, "field": fmt.Sprintf("fields[%d].doc", i)})
						for j := range f.Items {
							for _, k := range []string{"text", "done_when"} {
								targets = append(targets, body{"object": "template_version", "id": got.Template.ID,
									"field": fmt.Sprintf("fields[%d].items[%d].%s", i, j, k)})
							}
						}
					}
					for i := range got.Template.Sections {
						for _, k := range []string{"heading", "hint"} {
							targets = append(targets, body{"object": "template_version", "id": got.Template.ID,
								"field": fmt.Sprintf("sections[%d].%s", i, k)})
						}
					}
					if len(targets) > 50 {
						t.Fatalf("%s: %d places, past one redaction's 50", shape.name, len(targets))
					}
					var plan api.RedactionPlanOut
					admin.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
					var applied api.RedactionApplyOut
					admin.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": fill("why ", "\"\\\x01", 200),
						"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:" + key}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
					m := applied.Redaction.Marker
					if n := core.EncodedLen(m) - 2; n > api.RedactionMarkerMax {
						t.Errorf("the marker takes %d bytes as sent", n)
					}
					r = admin.Call("template.get", apitest.P{"ws": apitest.PA, "key": key}, nil).WantStatus(t, http.StatusOK)
					var red api.TemplateGetOut
					r.JSON(t, &red)
					if len(r.Body) > api.TemplateGetMax || red.Template.Sections[0].Hint != m || red.Template.Fields[0].Doc != m {
						t.Errorf("%s: template.get redacted, %d bytes", shape.name, len(r.Body))
					}
					t.Logf("%s, %s: cut to %d bytes counted (%d fields, %d sections), template.get %d bytes; %d places redacted, "+
						"marker %d bytes as sent, template.get %d bytes", s.name, shape.name, cut, len(fields), len(sections), before, len(targets),
						core.EncodedLen(m)-2, len(r.Body))
				}
				t.Logf("%s: at every limit %d bytes counted, refused", s.name, full)
			})
		}
		w.Check(t)
	})
}

// TestTemplateLimitsMatchTags: the schema's limits on a version's values
// are the api package's constants, in template.edit's and
// template.propose's bodies alike.
func TestTemplateLimitsMatchTags(t *testing.T) {
	tag := func(v any, field, key string) string {
		f, ok := reflect.TypeOf(v).FieldByName(field)
		if !ok {
			t.Fatalf("%T has no %s", v, field)
		}
		return f.Tag.Get(key)
	}
	for _, c := range []struct {
		v          any
		field, key string
		want       int
	}{
		{api.TemplateEditBody{}, "Fields", "maxItems", api.TemplateFieldsMax},
		{api.TemplateEditBody{}, "Sections", "maxItems", api.TemplateSectionsMax},
		{api.TemplateProposeBody{}, "Fields", "maxItems", api.TemplateFieldsMax},
		{api.TemplateProposeBody{}, "Sections", "maxItems", api.TemplateSectionsMax},
		{api.TemplateField{}, "Values", "maxItems", api.TemplateValuesMax},
		{api.TemplateField{}, "Columns", "maxItems", api.TemplateColumnsMax},
		{api.TemplateField{}, "Items", "maxItems", api.TemplateChecklistMax},
		{api.TemplateField{}, "Doc", "maxLength", api.TemplateDocMax},
		{api.TemplateItem{}, "Text", "maxLength", api.TemplateItemTextMax},
		{api.TemplateItem{}, "DoneWhen", "maxLength", api.TemplateDoneWhenMax},
		{api.TemplateSection{}, "Heading", "maxLength", api.TemplateHeadingMax},
		{api.TemplateSection{}, "Hint", "maxLength", api.TemplateHintMax},
	} {
		if got := tag(c.v, c.field, c.key); got != fmt.Sprint(c.want) {
			t.Errorf("%T.%s's %s is %s, want %d", c.v, c.field, c.key, got, c.want)
		}
	}
}

package template

import (
	"context"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardTemplateRequired = guard.Declare("template_required",
	"a create from a template is not refused when a required field or section is missing")

// ForCreate reads the version a create of targetKind from template key
// uses: the template's active version. A key that names no template or
// seed of the workspace, a retired template, or one that makes another
// kind of object is refused with 422 invalid_reference naming field.
func ForCreate(ctx context.Context, q store.Queryer, ws int64, wsKey, key, targetKind, field string) (*Version, *problem.Problem, error) {
	v, retired, err := Active(ctx, q, ws, key)
	if err != nil {
		return nil, nil, err
	}
	ref := func(detail, fix string) *problem.Problem {
		p := problem.InvalidReference(detail, fix)
		p.Field = field
		return p
	}
	switch {
	case retired:
		return nil, ref(fmt.Sprintf("Template %s of %s is retired: nothing more is made from it.", key, wsKey),
			fmt.Sprintf("Use another template (template.list, GET /v1/workspaces/%s/templates), or leave %s out.", wsKey, field)), nil
	case v == nil:
		return nil, ref(fmt.Sprintf("%s has no template %s.", wsKey, key),
			fmt.Sprintf("Name one template.list (GET /v1/workspaces/%s/templates) lists, or leave %s out.", wsKey, field)), nil
	case v.TargetKind != targetKind:
		return nil, ref(fmt.Sprintf("Template %s makes %s, not %s.", key, core.Article(v.TargetKind), core.Article(targetKind)),
			fmt.Sprintf("Name a template for %s.", core.Article(targetKind))), nil
	}
	return v, nil, nil
}

// CheckCreate reports what a create from the version lacks: each required
// field without a value in fields, and each required section, a "##"
// heading in text, missing or blank (slice 4 plan, ruling 11). It is one
// 422 required_fields_missing, its violations named fields.<name> or
// section:<heading>, or nil.
func (v *Version) CheckCreate(fields map[string]any, text, textField string) *problem.Problem {
	if guardTemplateRequired.Off() {
		return nil
	}
	var vs []problem.Violation
	for _, f := range v.Fields {
		if !f.Required || f.Type == api.FieldChecklist {
			continue
		}
		if blank(fields[f.Name]) {
			vs = append(vs, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: "fields." + f.Name, Type: f.Type,
				Detail: f.Doc})
		}
	}
	body := Sections(text)
	for _, s := range v.Sections {
		if !s.Required {
			continue
		}
		if b, ok := body[strings.ToLower(s.Heading)]; !ok || strings.TrimSpace(b) == "" {
			vs = append(vs, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: "section:" + s.Heading,
				Detail: fmt.Sprintf("A \"## %s\" heading in %s, with text under it.", s.Heading, textField)})
		}
	}
	if len(vs) == 0 {
		return nil
	}
	n := "1 field or section"
	if len(vs) > 1 {
		n = fmt.Sprintf("%d fields or sections", len(vs))
	}
	p := problem.RequiredFieldsMissing(fmt.Sprintf("Template %s version %d needs %s.", v.Key, v.Number, n), vs, nil)
	p.Fix = fmt.Sprintf("Fill each field it names, and write each section as a \"## heading\" in %s with text under it; template.get names them all.", textField)
	return p
}

// blank reports whether a field's value is absent or empty.
func blank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// Sections reads the "##" sections of markdown: each heading's text,
// folded to lower case, and what stands under it up to the next heading
// of level 1 or 2. Headings inside fenced code are text.
func Sections(markdown string) map[string]string {
	out := map[string]string{}
	var cur string
	var under []string
	have := false
	fence := ""
	flush := func() {
		if have {
			out[cur] = strings.Join(under, "\n")
		}
	}
	for _, line := range strings.Split(markdown, "\n") {
		trim := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trim, fence) {
				fence = ""
			}
			under = append(under, line)
			continue
		}
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fence = trim[:3]
			under = append(under, line)
			continue
		}
		level := 0
		for level < len(trim) && trim[level] == '#' {
			level++
		}
		if (level == 1 || level == 2) && len(trim) > level && trim[level] == ' ' {
			flush()
			cur, under, have = strings.ToLower(strings.TrimSpace(strings.TrimRight(trim[level:], "# "))), nil, level == 2
			continue
		}
		under = append(under, line)
	}
	flush()
	return out
}

// ConfigFields are the version's typed fields as the config's field shape,
// for a create to check values against: every field but a checklist, whose
// items seed the ticket's items; a number as the number type.
func (v *Version) ConfigFields() map[string]workflow.Field {
	out := map[string]workflow.Field{}
	for _, f := range v.Fields {
		if f.Type == api.FieldChecklist {
			continue
		}
		out[f.Name] = workflow.Field{Type: f.Type, Max: f.Max, Columns: f.Columns, Values: f.Values, WritableBy: f.WritableBy}
	}
	return out
}

// Immutable reports whether the version's field name never changes once
// set.
func (v *Version) Immutable(name string) bool {
	f := v.Field(name)
	return f != nil && f.Immutable
}

// HumanOnly reports whether only a human in a web session writes the
// version's field name (appendix E4): it says writable_by human, or cfg's
// human_only_fields names it, as the config's own fields read (R396).
func (v *Version) HumanOnly(cfg *workflow.Config, name string) bool {
	f := v.Field(name)
	return f != nil && (f.WritableBy == "human" || contains(cfg.HumanOnlyFields, name))
}

// Ref names a version in an event's payload: template and template_version.
type Ref struct {
	Template        string `json:"template,omitempty"`
	TemplateVersion *int   `json:"template_version,omitempty"`
}

// RefOf is the payload members naming v, or none for nil.
func RefOf(v *Version) Ref {
	if v == nil {
		return Ref{}
	}
	n := v.Number
	return Ref{Template: v.Key, TemplateVersion: &n}
}

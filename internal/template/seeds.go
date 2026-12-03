package template

import (
	"sort"

	"baton/internal/api"
)

// Baton's seeds (slice 4 plan, ruling 12): version 0 of each template a
// workspace has before anyone edits it, built in, never stored. A
// workspace's first edit of a seed's key writes its version 1, and the
// seed stays version 0.
var seeds = map[string]Version{
	"bug-report": {Key: "bug-report", TargetKind: api.TemplateTicket, Target: "bug",
		Fields: []api.TemplateField{
			{Name: "environment", Type: "text", Max: 200, Doc: "Where it happens: the build, the platform, the account kind."},
			{Name: "checks", Type: api.FieldChecklist, Doc: "What the fix needs, as the ticket's items.",
				Items: []api.TemplateItem{
					{Text: "Reproduce the bug", DoneWhen: "A failing test or a recorded run shows it"},
					{Text: "Fix it and verify the fix", DoneWhen: "The failing test passes and no other test fails"},
				}},
		},
		Sections: []api.TemplateSection{
			{Heading: "Steps to reproduce", Required: true, Hint: "Numbered steps from a clean start."},
			{Heading: "Expected", Hint: "What should happen."},
			{Heading: "Actual", Hint: "What happens instead."},
		}},
	"design-brief": {Key: "design-brief", TargetKind: api.TemplateTicket, Target: "task",
		Fields: []api.TemplateField{
			{Name: "owner_signoff", Type: "text", Max: 500, WritableBy: "human", Doc: "The owner's sign-off, written by a person."},
		},
		Sections: []api.TemplateSection{
			{Heading: "Problem", Required: true, Hint: "Who has the problem, and what it costs them."},
			{Heading: "Constraints", Hint: "What any answer must keep."},
			{Heading: "Options", Hint: "The candidates, each with its trade-off."},
		}},
	"hand-off": {Key: "hand-off", TargetKind: api.TemplateEntry, Target: "handoff",
		Sections: []api.TemplateSection{
			{Heading: "Done", Required: true, Hint: "What is finished and where it is."},
			{Heading: "Next", Required: true, Hint: "The next step, small enough to start now."},
			{Heading: "Open questions", Hint: "What is not settled, and who can settle it."},
		}},
	"pull-request": {Key: "pull-request", TargetKind: api.TemplateEntry, Target: "evidence",
		Sections: []api.TemplateSection{
			{Heading: "Summary", Required: true, Hint: "What changes, and why."},
			{Heading: "Testing", Required: true, Hint: "How it was checked."},
			{Heading: "Risks", Hint: "What could break, and how it would show."},
		}},
	"measurement": {Key: "measurement", TargetKind: api.TemplateTicket, Target: "task",
		Fields: []api.TemplateField{
			{Name: "metric", Type: "text", Max: 200, Required: true, Doc: "What is measured, and in which unit."},
			{Name: "pass_rule", Type: "text", Max: 300, Required: true, Immutable: true,
				Doc: "The rule a result must meet, set before measuring and never changed after."},
		},
		Sections: []api.TemplateSection{
			{Heading: "Method", Required: true, Hint: "How it is measured, so another can repeat it."},
		}},
	"decision-request": {Key: "decision-request", TargetKind: api.TemplateDecision,
		Sections: []api.TemplateSection{
			{Heading: "Background", Required: true, Hint: "What led here, in a few lines, and how things stand today, with a screenshot."},
			{Heading: "If we wait", Hint: "What happens while nobody decides."},
		}},
}

// Seed is Baton's seed of key, version 0, or nil when key names none.
func Seed(key string) *Version {
	s, ok := seeds[key]
	if !ok {
		return nil
	}
	v := s
	v.Fields = append([]api.TemplateField(nil), s.Fields...)
	v.Sections = append([]api.TemplateSection(nil), s.Sections...)
	return &v
}

// SeedKeys lists the seeds' keys in order.
func SeedKeys() []string {
	out := make([]string, 0, len(seeds))
	for k := range seeds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

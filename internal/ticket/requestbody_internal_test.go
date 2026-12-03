package ticket

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/mdref"
)

// TestRequestBody: the request's body for each reason and detail says
// whom the board would have picked and why not, and the choices check
// (choices_as_question) reads no choice in any of them.
func TestRequestBody(t *testing.T) {
	three := []string{"PA-3", "PA-4", "PA-5"}
	for _, c := range []struct {
		v    api.AssignedView
		want string
	}{
		{api.AssignedView{Reason: api.AssignNotSure, Best: "impl-1", N: 1, Tickets: []string{"PA-3"}},
			"Who should take PA-8? The board is not sure: its best match is impl-1, which worked on 1 similar ticket (PA-3); it picks only after 2. Set the assignee, then answer with whom and why."},
		{api.AssignedView{Reason: api.AssignNotSure, Best: "impl-1", N: 3, Tickets: three}, "not far enough ahead of the next agent."},
		{api.AssignedView{Reason: api.AssignBusy, Detail: api.AssignDetailClaims, Best: "impl-2", N: 3, Tickets: three}, "at its claim limit."},
		{api.AssignedView{Reason: api.AssignBusy, Detail: api.AssignDetailOpen, Best: "impl-2", N: 3, Tickets: three}, "5 open assigned tickets."},
		{api.AssignedView{Reason: api.AssignNoAgent, Detail: api.AssignDetailRole, Best: "impl-2", N: 2, Tickets: three[:2]}, "may not start this type."},
		{api.AssignedView{Reason: api.AssignNoAgent, Detail: api.AssignDetailDisabled, Best: "impl-2", N: 2}, "it is disabled."},
		{api.AssignedView{Reason: api.AssignNoAgent, Detail: api.AssignDetailAway, Best: "impl-2", N: 2}, "no session in 7 days."},
		{api.AssignedView{Reason: api.AssignNoHistory, Detail: api.AssignDetailUnworked}, "no agent has worked on its similar tickets."},
		{api.AssignedView{Reason: api.AssignNoHistory}, "it found no similar tickets."},
		{api.AssignedView{Reason: api.AssignHumanOnly},
			"Who should take PA-8? An admin has made assignees a person's choice, so the board picks nobody for an agent's ticket. Set the assignee, then answer with whom and why."},
		{api.AssignedView{Reason: api.AssignNoAgent}, "The board is not sure: no agent leads."},
		{api.AssignedView{Reason: api.AssignNoAgent, Detail: "other", Best: "impl-2", N: 2}, "but it cannot take it."},
	} {
		body := requestBody("PA-8", &c.v)
		if !strings.Contains(body, c.want) || !strings.HasSuffix(body, "Set the assignee, then answer with whom and why.") {
			t.Errorf("%s/%s: %q; want %q in it", c.v.Reason, c.v.Detail, body, c.want)
		}
		if ch := mdref.Choices(body); len(ch) > 0 {
			t.Errorf("%s/%s: the choices check reads %q in %q", c.v.Reason, c.v.Detail, ch, body)
		}
	}
}

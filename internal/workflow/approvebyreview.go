package workflow

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/guard"
	"baton/internal/problem"
)

// ApproveByReview is the workspace's Approve by review setting (BAT-249):
// while on, a READY review by an agent or person that worked on no part of
// a ticket approves it, where the ticket is in scope. Turning it on, or
// widening its scope, lowers the floor: only a person on the web makes it
// (FloorChanges; no proposal does). Read it with ApproveByReviewSettings.
type ApproveByReview struct {
	On            bool     `json:"on,omitempty" doc:"A qualifying READY review approves a ticket waiting for approval; false when absent. Only a person turns it on or widens it, on the web"`
	Types         []string `json:"types,omitempty" doc:"The types it covers, each one of types; empty covers every type"`
	Priorities    []string `json:"priorities,omitempty" doc:"The priorities it covers, each one of priorities; empty covers every priority. normal and low when the setting is absent"`
	ExcludeLabels []string `json:"exclude_labels,omitempty" doc:"A ticket that has ever carried any of these labels is never approved by review; it may name a label not yet defined. security when the setting is absent"`
	ReviewerRoles []string `json:"reviewer_roles,omitempty" doc:"The roles whose holders' READY reviews count; empty means any role"`
}

// ApproveByReviewDefaults is the setting when the config has none: off,
// normal and low priorities, every type, never a ticket labelled
// security.
var ApproveByReviewDefaults = ApproveByReview{Types: []string{}, Priorities: []string{"normal", "low"}, ExcludeLabels: []string{"security"}, ReviewerRoles: []string{}}

// ApproveByReviewRules is the paragraph session.start gives an agent for
// each workspace with Approve by review on; never written into
// agent_rules.
const ApproveByReviewRules = "Approve by review is on here: a READY review from an agent that held no claim on a ticket approves it, within the scope Config shows. Review only tickets you did not work on. Write READY only when you would approve it yourself; write a blocker finding when you would not. Never change a ticket's type, labels or priority to bring it into scope. A ticket approved by review may be sent back by a person: if it was, start again from their reason."

// ApproveByReviewMax is the most items of each of the setting's lists.
const ApproveByReviewMax = 20

// ApproveByReviewSettings is the config's setting, its defaults when
// absent. Its priorities default to those of normal and low the config
// declares.
func (c Config) ApproveByReviewSettings() ApproveByReview {
	if c.ApproveByReview != nil {
		s := *c.ApproveByReview
		for _, l := range []*[]string{&s.Types, &s.Priorities, &s.ExcludeLabels, &s.ReviewerRoles} {
			if *l == nil {
				*l = []string{}
			}
		}
		return s
	}
	s := ApproveByReviewDefaults
	s.Priorities = []string{}
	for _, p := range ApproveByReviewDefaults.Priorities {
		if contains(c.Priorities, p) {
			s.Priorities = append(s.Priorities, p)
		}
	}
	s.Types = []string{}
	s.ExcludeLabels = slices.Clone(ApproveByReviewDefaults.ExcludeLabels)
	s.ReviewerRoles = []string{}
	return s
}

// ApprovesByReview says the setting is on.
func (c Config) ApprovesByReview() bool {
	return c.ApproveByReview != nil && c.ApproveByReview.On
}

// Covers says the setting's scope covers a ticket of type typ at priority
// with labels: an empty list covers every value.
func (s ApproveByReview) Covers(typ, priority string, labels []string) (bool, string) {
	if len(s.Types) > 0 && !contains(s.Types, typ) {
		return false, "type " + typ
	}
	if len(s.Priorities) > 0 && !contains(s.Priorities, priority) {
		return false, "priority " + priority
	}
	for _, l := range labels {
		if contains(s.ExcludeLabels, l) {
			return false, "labelled " + l
		}
	}
	return true, ""
}

// SendBackEdge is the move a person sends a ticket approved out of state
// back along: a human-only edge from the approve edge's target to the
// reject edge's target. ok is false when the workflow has none.
func SendBackEdge(w Workflow, state string) (Transition, bool) {
	approve, ok := approveEdge(Config{Workflow: w}, state)
	if !ok {
		return Transition{}, false
	}
	var back string
	for _, e := range w.Transitions {
		if contains(e.From, state) && strings.EqualFold(e.Label, "reject") {
			back = e.To
		}
	}
	for _, e := range w.Transitions {
		if back != "" && e.To == back && contains(e.From, approve.To) && e.Guards.HumanOnly {
			return e, true
		}
	}
	return Transition{}, false
}

// ApproveEdge is the move out of state labelled approve, if any.
func ApproveEdge(w Workflow, state string) (Transition, bool) {
	return approveEdge(Config{Workflow: w}, state)
}

// ProblemNeedsSendBack refuses turning the setting on where a ticket
// approved by review has no move back to review for a person.
const ProblemNeedsSendBack = "approve_by_review_needs_send_back"

// WarnUnknownExcludedLabel warns of an excluded label the config does not
// declare: kept for the day one is added.
const WarnUnknownExcludedLabel = "excluded_label_unknown"

var guardNeedsSendBack = guard.Declare("approve_by_review_needs_send_back",
	"config.change refuses approve_by_review on while an approving state has no human-only move back to review from where it approves to")

// validateApproveByReview checks the setting's lists against the config,
// and that every approving state of the ticket workflow has its send-back
// move while it is on.
func validateApproveByReview(cfg Config, v *violations) {
	s := cfg.ApproveByReview
	if s == nil {
		return
	}
	for _, l := range []struct {
		name string
		list []string
		in   []string
	}{{"types", s.Types, cfg.Types}, {"priorities", s.Priorities, cfg.Priorities}, {"exclude_labels", s.ExcludeLabels, nil}, {"reviewer_roles", s.ReviewerRoles, nil}} {
		if len(l.list) > ApproveByReviewMax {
			v.add("approve_by_review."+l.name, fmt.Sprintf("approve_by_review.%s lists %d; at most %d", l.name, len(l.list), ApproveByReviewMax))
		}
		for _, x := range l.list {
			if l.in != nil && !contains(l.in, x) {
				v.add("approve_by_review."+l.name, fmt.Sprintf("approve_by_review.%s names %q, which is not one of %s", l.name, x, l.name))
			}
		}
	}
	if !s.On || guardNeedsSendBack.Off() {
		return
	}
	for _, st := range cfg.Workflow.States {
		if !st.OpensApproval() {
			continue
		}
		if _, ok := approveEdge(cfg, st.Name); !ok {
			continue
		}
		if _, ok := SendBackEdge(cfg.Workflow, st.Name); !ok {
			v.list = append(v.list, problem.Violation{Code: ProblemNeedsSendBack, Field: "approve_by_review.on",
				Detail: fmt.Sprintf("approve_by_review is on, but nothing moves a ticket approved out of %q back: add a human-only move, with a reason, from the approve move's target to the reject move's", st.Name)})
		}
	}
}

// approveByReviewWarnings warns of excluded labels the config does not
// declare.
func approveByReviewWarnings(cfg Config) []problem.Violation {
	var out []problem.Violation
	if s := cfg.ApproveByReview; s != nil {
		for _, l := range s.ExcludeLabels {
			if !contains(cfg.Labels, l) {
				out = append(out, problem.Violation{Code: WarnUnknownExcludedLabel, Field: "approve_by_review.exclude_labels",
					Detail: fmt.Sprintf("approve_by_review excludes %q, which is not one of labels yet; it applies once it is", l)})
			}
		}
	}
	return out
}

var guardFloorApproveByReview = guard.Declare("approve_by_review_web_only",
	"turning approve_by_review on or widening its scope is a floor change no proposal makes")

// approveByReviewFloor adds the floor change of turning the setting on or
// widening what it approves: a type, a priority or a reviewer role it did
// not cover, or a label it no longer excludes. Lists are compared as the
// sets they cover, empty covering all.
func approveByReviewFloor(l *floorList, cur, next Config) {
	if !next.ApprovesByReview() || guardFloorApproveByReview.Off() {
		return
	}
	if !cur.ApprovesByReview() {
		l.add("approve_by_review", "agents' READY reviews would approve tickets")
		l.say("approve_by_review", "Agents' READY reviews will approve tickets in scope. Only people approved them before.")
		return
	}
	c, n := cur.ApproveByReviewSettings(), next.ApproveByReviewSettings()
	widens := func(was, now []string) bool {
		if len(was) == 0 {
			return false
		}
		if len(now) == 0 {
			return true
		}
		for _, x := range now {
			if !contains(was, x) {
				return true
			}
		}
		return false
	}
	dropped := false
	for _, x := range c.ExcludeLabels {
		if !contains(n.ExcludeLabels, x) {
			dropped = true
		}
	}
	if widens(c.Types, n.Types) || widens(c.Priorities, n.Priorities) || widens(c.ReviewerRoles, n.ReviewerRoles) || dropped {
		l.add("approve_by_review", "agents' READY reviews would approve tickets they did not approve before")
		l.say("approve_by_review", "Agents' READY reviews will approve tickets outside the scope they approved before. Only people approved those.")
	}
}

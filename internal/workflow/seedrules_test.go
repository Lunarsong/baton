package workflow

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestSeedRulesMoveTickets (R384): a new workspace's agent rules say how to
// move tickets as you work.
func TestSeedRulesMoveTickets(t *testing.T) {
	for _, s := range []string{"claim with move_to into In progress", "write a hand-off and release it", "move it into review when done"} {
		if !strings.Contains(SeedAgentRules, s) {
			t.Errorf("the seed agent rules do not say %q", s)
		}
	}
}

// TestSeedRulesStepTickets (R394, R408): a new workspace's agent rules say
// new work on a step is a ticket made from it, with the arc as its parent,
// and to open each step's tickets while shaping.
func TestSeedRulesStepTickets(t *testing.T) {
	for _, s := range []string{"New work on a step is a ticket made from it", "fields.from_item", "the arc as its parent",
		"Open each step's tickets while shaping."} {
		if !strings.Contains(SeedAgentRules, s) {
			t.Errorf("the seed agent rules do not say %q", s)
		}
	}
}

// TestSeedRulesDecisionKind (R407): a new workspace's agent rules say to
// give each decision its kind, whose goes_to adds people and roles and
// whose weighs_in asks people for a leaning.
func TestSeedRulesDecisionKind(t *testing.T) {
	if s := "Give each decision its kind, whose goes_to adds people and roles and whose weighs_in asks people for a leaning."; !strings.Contains(SeedAgentRules, s) {
		t.Errorf("the seed agent rules do not say %q", s)
	}
}

// TestSeedRulesMockup (BAT-148): a new workspace's agent rules say to
// attach a mock-up of an arc's result, with callouts where they help.
func TestSeedRulesMockup(t *testing.T) {
	if s := "attach a mock-up of the result and name it in the arc's pictures, with callouts where they help."; !strings.Contains(SeedAgentRules, s) {
		t.Errorf("the seed agent rules do not say %q", s)
	}
}

// TestSeedRulesChoices (BAT-227): a new workspace's agent rules say that
// information goes in a question entry and a choice that holds work up in
// a decision.
func TestSeedRulesChoices(t *testing.T) {
	for _, s := range []string{"Information goes in a question entry", "a choice that holds work up goes in a decision"} {
		if !strings.Contains(SeedAgentRules, s) {
			t.Errorf("the seed agent rules do not say %q", s)
		}
	}
}

// TestSeedRulesRoom: a new workspace's agent rules leave at least 500 of
// AgentRulesMax's characters free, for the workspace's own rules.
func TestSeedRulesRoom(t *testing.T) {
	if n := utf8.RuneCountInString(SeedAgentRules); n > AgentRulesMax-500 {
		t.Errorf("the seed agent rules are %d characters, over %d: %d of %d left free", n, AgentRulesMax-500, AgentRulesMax-n, AgentRulesMax)
	}
}

// TestArcGuide (R408, R394, BAT-183): how arcs work says a plan is a few
// outcome steps, a pull request is a ticket under a step, each piece's
// ticket is opened from its step (baton step ticket), a step is settled on
// itself with its evidence, a rewritten plan's tickets move onto its new
// steps, tickets are filed in Baton, not another tracker, and a search comes
// before filing one (BAT-296), within 1 KB as session.start sends it.
func TestArcGuide(t *testing.T) {
	for _, s := range []string{"3 to 8 outcome steps", "One pull request is a ticket under a step, never a step", "open a ticket for each piece",
		"fields.from_item the step", "baton step ticket", "File tickets in Baton, not another tracker; first run baton search WORDS", "url_kind pull_request",
		"Done when is its finish line, not its status", "item.update (state done)", "item.settle",
		"rewriting a plan, move its tickets onto the new steps with ticket.update fields.from_item"} {
		if !strings.Contains(ArcGuide, s) {
			t.Errorf("the arc guide does not say %q", s)
		}
	}
	var sent bytes.Buffer
	enc := json.NewEncoder(&sent)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ArcGuide); err != nil {
		t.Fatal(err)
	}
	if n := sent.Len() - 1; n > 1024 { // less Encode's own line end
		t.Errorf("the arc guide is %d bytes as sent, over 1,024", n)
	}
}

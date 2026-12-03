package workflow

import (
	"fmt"
	"slices"
	"strings"
)

// BehindCheckAfterH is behind_check_after_h: hours before a Not moved
// ticket's Check row, 0 meaning the default.
type BehindCheckAfterH struct {
	NotMoved int `json:"not_moved,omitempty" minimum:"1" maximum:"720" doc:"Hours, for every reason but done_unmoved; 24 when absent"`
	SaidDone int `json:"said_done,omitempty" minimum:"1" maximum:"720" doc:"Hours, for done_unmoved; when absent, an agent's note saying the work is done warns the agent only and makes no Check row"`
}

// The Check row's wait (BAT-D50 B): a day for a ticket worked and not
// moved. A ticket its agent said is done has a row only when the config
// sets behind_check_after_h.said_done.
const (
	NotMovedCheckAfterH = 24
	// CheckAfterHMax is the longest wait behind_check_after_h sets.
	CheckAfterHMax = 720
	// DoneWordMax is the longest of a workspace's done_words, in bytes.
	DoneWordMax = 40
)

// DoneWordsSeed are Baton's own words that say work is done.
var DoneWordsSeed = []string{"installed", "merged", "fixed in", "shipped", "deployed"}

// FlowChecksOn reports whether the flow checks warn: on unless the config
// sets flow_checks off.
func (c *Config) FlowChecksOn() bool { return c.FlowChecks != "off" }

// ClaimMovesOn reports whether an agent's claim moves its ticket into
// work: off unless the config sets claim_moves true.
func (c *Config) ClaimMovesOn() bool { return c.ClaimMoves != nil && *c.ClaimMoves }

// ReleaseMovesBackOn reports whether a release moves its ticket back to
// ready: off unless the config sets release_moves_back true.
func (c *Config) ReleaseMovesBackOn() bool { return c.ReleaseMovesBack != nil && *c.ReleaseMovesBack }

// SaidDoneCheckOn reports whether a ticket its agent said is done gives
// the agent's person a Check row: off unless the config sets
// behind_check_after_h.said_done.
func (c *Config) SaidDoneCheckOn() bool {
	return c.BehindCheckAfterH != nil && c.BehindCheckAfterH.SaidDone > 0
}

// BehindCheckAfterOf is how long, in milliseconds, a ticket stays Not
// moved before its Check row: for done_unmoved when saidDone (0 while
// SaidDoneCheckOn is false), else for every other reason.
func (c *Config) BehindCheckAfterOf(saidDone bool) int64 {
	b := c.BehindCheckAfterH
	if saidDone {
		if b == nil {
			return 0
		}
		return int64(b.SaidDone) * 3600 * 1000
	}
	h := NotMovedCheckAfterH
	if b != nil && b.NotMoved > 0 {
		h = b.NotMoved
	}
	return int64(h) * 3600 * 1000
}

// DoneWordsOf are Baton's done words and the workspace's own, in lower
// case, each once.
func (c *Config) DoneWordsOf() []string {
	out := append([]string(nil), DoneWordsSeed...)
	for _, w := range c.DoneWords {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// validateFlow checks flow_checks, behind_check_after_h and done_words.
func validateFlow(cfg Config, v *violations) {
	if cfg.FlowChecks != "" && cfg.FlowChecks != "warn" && cfg.FlowChecks != "off" {
		v.add("flow_checks", fmt.Sprintf("flow_checks %q is not warn or off", cfg.FlowChecks))
	}
	if b := cfg.BehindCheckAfterH; b != nil {
		for _, f := range []struct {
			name string
			h    int
		}{{"not_moved", b.NotMoved}, {"said_done", b.SaidDone}} {
			if f.h < 0 || f.h > CheckAfterHMax {
				v.add("behind_check_after_h."+f.name, fmt.Sprintf("behind_check_after_h.%s is %d; it is from 1 to %d hours", f.name, f.h, CheckAfterHMax))
			}
		}
	}
	if len(cfg.DoneWords) > 20 {
		v.add("done_words", fmt.Sprintf("done_words has %d words; at most 20", len(cfg.DoneWords)))
	}
	for i, w := range cfg.DoneWords {
		if t := strings.TrimSpace(w); t == "" || len(t) > DoneWordMax || strings.ContainsAny(t, "\n\t") {
			v.add(fmt.Sprintf("done_words[%d]", i), fmt.Sprintf("done_words[%d] %q is not a word or phrase of 1 to %d bytes on one line", i, w, DoneWordMax))
		}
	}
}

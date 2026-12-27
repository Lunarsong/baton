// Package redact is redaction (slice 4 plan, section 4; appendix D6; rulings
// 9 and 10): an admin, on the web, replaces stored text or a file with a
// marker everywhere Baton keeps it, through the places internal/textstore
// registers, with the hash chain still verifying. redaction.plan previews
// it outside the lock; redaction.apply does it in one command and records
// redaction.applied.
//
// Observers keep copies outside Baton: each registered observer is called
// in the redaction's command with what was redacted, and what it reports
// joins the plan and the record.
package redact

import (
	"sort"
	"sync"

	"baton/internal/core"
	"baton/internal/textstore"
)

// Target is one thing to redact (textstore.Target): an object's field, or
// a span of it.
type Target = textstore.Target

// Redacted is what a redaction redacted, as an observer is told: its
// targets, and the tickets whose text changed.
type Redacted struct {
	Targets []Target
	Tickets []string
}

// observer is one registered observer.
type observer struct {
	name string
	fn   func(c *core.Cmd, r Redacted) ([]string, error)
}

var (
	mu        sync.Mutex
	observers []observer
	// namesRebuild rebuilds the names of the documents whose versions a
	// redaction rewrote, from the text as redacted (R335): doc's, which
	// app hands here, since redact imports no doc.
	namesRebuild func(c *core.Cmd, versionIDs []string, seq int64) error
	// searchRebuild makes the search copies of the decisions a redaction
	// rewrote anew, from their texts as redacted: decision's, which app
	// hands here, since redact imports no decision.
	searchRebuild func(c *core.Cmd, decisionIDs []string) error
)

// UseSearchRebuild sets what makes a redacted decision's search copy anew;
// a redaction that rewrites a decision or an answer without one refuses.
func UseSearchRebuild(fn func(c *core.Cmd, decisionIDs []string) error) { searchRebuild = fn }

// UseNamesRebuild sets what rebuilds a redacted version's document's
// names; a redaction that rewrites a version without one refuses.
func UseNamesRebuild(fn func(c *core.Cmd, versionIDs []string, seq int64) error) { namesRebuild = fn }

// Observe registers a redaction observer, called in the redaction's
// command with what it redacted; the lines it reports join the plan and
// the record, and an error refuses the redaction. It takes the place of
// an observer of the same name, so a module may register its own each
// time it is provided.
func Observe(name string, fn func(c *core.Cmd, r Redacted) (report []string, err error)) {
	mu.Lock()
	defer mu.Unlock()
	for i := range observers {
		if observers[i].name == name {
			observers[i].fn = fn
			return
		}
	}
	observers = append(observers, observer{name: name, fn: fn})
}

// Observers returns the registered observers' names, sorted.
func Observers() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(observers))
	for _, o := range observers {
		out = append(out, o.name)
	}
	sort.Strings(out)
	return out
}

// SavedObservers returns a function that puts the observers back as they
// are now, for a test that registers one of its own.
func SavedObservers() func() {
	mu.Lock()
	defer mu.Unlock()
	saved := append([]observer(nil), observers...)
	return func() {
		mu.Lock()
		defer mu.Unlock()
		observers = saved
	}
}

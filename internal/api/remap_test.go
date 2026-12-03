package api_test

import (
	"testing"

	"baton/internal/api"
)

// TestOnlyConfigChangeRemaps (slice 2d plan, section 4; R176): only
// config.change records ticket.state_remapped, the event of a state map
// moving a ticket out of a removed state, so no other operation can move
// a ticket with no move of its own.
func TestOnlyConfigChangeRemaps(t *testing.T) {
	const remapped = "ticket.state_remapped"
	declared := false
	for _, s := range append(api.Specs(), api.SystemSpecs()...) {
		if !contains(s.Events, remapped) {
			continue
		}
		if s.Name != "config.change" {
			t.Errorf("%s declares %s, which only config.change records", s.Name, remapped)
		}
		declared = true
	}
	if !declared {
		t.Errorf("config.change does not declare %s", remapped)
	}
}

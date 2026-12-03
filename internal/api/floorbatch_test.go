package api_test

import (
	"testing"

	"baton/internal/api"
)

// TestFloorLoweringNeverBatched (R444, BAT-D48 B; proposal's Consume
// refuses a lowering in a batch, guard admin_floor_batch, which
// TestFloorLoweringBatchRefused exercises): a proposal that lowers the human-only
// floor is a config.change, approved one at a time by a person or an agent
// holding Admin, so no batch operation takes config.change as its item.
func TestFloorLoweringNeverBatched(t *testing.T) {
	for _, s := range api.Specs() {
		if s.Batch == "config.change" {
			t.Errorf("%s batches config.change: a floor-lowering proposal would be approved in a batch", s.Name)
		}
	}
}

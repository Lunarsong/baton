package core_test

import (
	"testing"

	"baton/internal/check"
	"baton/internal/core"
)

// TestIdemTTLMatchesCheck pins the audit's key life to the write path's:
// check declares its own so that it imports no core (TestImportGraph), and
// the two must stay one value.
func TestIdemTTLMatchesCheck(t *testing.T) {
	if core.IdemTTL != check.IdemTTL {
		t.Fatalf("core.IdemTTL is %v, check.IdemTTL is %v: one key life, two values", core.IdemTTL, check.IdemTTL)
	}
}

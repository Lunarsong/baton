package similar

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// TestMarkerExact (R442): a value is a redaction's marker only as redact
// writes it, "redacted by " in lower case and within its 120 bytes, so a
// real title or path that begins "Redacted by" keeps its terms and rows.
func TestMarkerExact(t *testing.T) {
	marker := "redacted by lead, 17 Nov: customer name in the title"
	for _, c := range []struct {
		v    string
		want bool
	}{
		{marker, true},
		{"redacted by lead, 17 Nov: path cut at a", true},
		{"Redacted by the vendor's patch, checkout totals drift", false},
		{"REDACTED BY LEAD, 17 Nov: customer name", false},
		{"redacted by " + strings.Repeat("x", api.RedactionMarkerMax), false},
		{"checkout/totals.go", false},
	} {
		if got := redacted(c.v); got != c.want {
			t.Errorf("redacted(%q) = %v; want %v", c.v, got, c.want)
		}
	}
}

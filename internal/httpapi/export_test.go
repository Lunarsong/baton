package httpapi

import "time"

// WithEngine is withEngine, for the status table's test of a 500.
var WithEngine = withEngine

// HeaderForwarded and HeaderCFConnectingIP are headerForwarded and
// headerCFConnectingIP, which a test pins equal to config's.
const (
	HeaderForwarded      = headerForwarded
	HeaderCFConnectingIP = headerCFConnectingIP
)

// FitSchemaRefusal is fitSchemaRefusal, the backstop for a schema refusal
// that grouping still leaves past its envelope.
var FitSchemaRefusal = fitSchemaRefusal

// SetSlowAfter sets how long a request runs before the slow-request line,
// and returns the restore.
func SetSlowAfter(d time.Duration) func() {
	old := slowAfter
	slowAfter = d
	return func() { slowAfter = old }
}

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The report keeps a sample of at most 5 of the internal problems the write
// time-out made busy, beside the early busy refusals, and counts none of
// them as unexpected: a 503 after the time-out is no failure (R289 S2).
func TestReportSamplesBusyInternal(t *testing.T) {
	c := counters{Busy: 8, TimedOut: 7, BusyEarly: 1, BusyEarlyErrors: []string{"ticket.transition after 3ms: database is locked"}}
	for i := range 7 {
		c.BusyInternal = append(c.BusyInternal, fmt.Sprintf("link.add: timeout: context deadline exceeded (%d)", i))
	}
	var r Report
	c.into(&r)
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Sample     []string `json:"busy_from_internal_samples"`
		Unexpected []string `json:"unexpected_errors"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sample) != 5 || out.Sample[0] != c.BusyInternal[0] {
		t.Errorf("the sample %q, want the first 5 of %d", out.Sample, len(c.BusyInternal))
	}
	if len(out.Unexpected) != 1 || !strings.Contains(out.Unexpected[0], "database is locked") {
		t.Errorf("unexpected errors %q, want the early busy alone", out.Unexpected)
	}
}

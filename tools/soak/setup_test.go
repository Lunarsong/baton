package main

import (
	"errors"
	"testing"
)

// A fault in the world's set-up is run's error: the test that called run
// fails, and the test binary goes on, its server closed.
func TestSetupFaultIsRunsError(t *testing.T) {
	o := defaults()
	o.rounds, o.nonDurable, o.remapAtCap = 1, true, false
	o.setupFault = errors.New("set-up: a fault")
	if _, err := run(o); !errors.Is(err, o.setupFault) {
		t.Fatalf("run: %v; want the set-up fault", err)
	}
	if building.Load() {
		t.Error("run returned with the set-up still marked as building")
	}
}

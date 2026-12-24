package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

// A set-up call answered busy, which changed nothing, is asked again: a
// loaded host slows the world's building and does not end the run.
func TestSetupAsksABusyServerAgain(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked < 3 {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"type":"urn:baton:problem:busy","title":"Service Unavailable","status":503,"code":"busy","detail":"It changed nothing.","retryable":true}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	s := &soak{url: srv.URL, hc: srv.Client()}
	if res := s.call(s.newClient("web", nil), "ticket.get", map[string]string{"key": "PA-1"}, nil, http.StatusOK); res.Status != http.StatusOK || asked != 3 {
		t.Fatalf("answered %d after %d calls", res.Status, asked)
	}
}

// A round's read of a board answered busy says nothing of the board: it is
// asked again, and is no violation.
func TestBoardCheckAsksABusyServerAgain(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked < 3 {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"type":"urn:baton:problem:busy","title":"Service Unavailable","status":503,"code":"busy","detail":"Nothing was changed.","retryable":true}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"columns":[{"cards":[{"key":"PA-1"}]}]}`))
	}))
	defer srv.Close()
	s := &soak{url: srv.URL, hc: srv.Client()}
	s.arcs = &arcsSoak{board: &web{c: s.newClient("web", nil)}}
	if keys, err := s.boardCards(context.Background(), "PA"); err != nil || len(keys) != 1 || asked != 3 {
		t.Fatalf("read %v, %v after %d calls", keys, err, asked)
	}
}

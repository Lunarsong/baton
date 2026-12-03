package main

import (
	"strings"
	"testing"
)

// The timed remap at the cap passes only when every ticket in staging was
// remapped. It has its own write time-out (R189), so a 503 busy there is a
// failure, as any other refusal is.
func TestRemapVerdict(t *testing.T) {
	if v := remapVerdict(atCap, atCap, 200, "", nil, atCap); v != "" {
		t.Fatalf("a whole remap at the cap failed: %s", v)
	}
	if v := remapVerdict(atCap, atCap, 503, "busy", []byte(`{"code":"busy"}`), 0); !strings.Contains(v, "503 busy") {
		t.Fatalf("a 503 busy at the cap: verdict %q, want a failure", v)
	}
	if v := remapVerdict(atCap, atCap, 422, "remap_too_large", nil, 0); v == "" {
		t.Fatal("a refused remap at the cap passed")
	}
	if v := remapVerdict(atCap-1, atCap, 200, "", nil, atCap-1); v == "" {
		t.Fatal("a remap short of the cap passed")
	}
}

// An agent's claim in PW is refused wip_limit_reached when PW's agents
// hold its workspace limit of live claims (R480), or when its claims
// changed during the call; never under the limit with them unchanged, nor
// against another limit, nor in a PW with none.
func TestPWLimitVerdict(t *testing.T) {
	at := pwClaimRead{rows: []string{"a", "b", "c", "d", "e", "f", "g"}, live: 6}
	under := pwClaimRead{rows: []string{"a", "b", "c", "d", "e", "f"}, live: 5}
	changed := pwClaimRead{rows: []string{"a", "b", "c", "d", "e", "f", "h"}, live: 6}
	for _, c := range []struct {
		name             string
		limit, held, got int
		before, after    pwClaimRead
		pass             bool
	}{
		{"at the limit", 6, 6, 6, at, at, true},
		{"under it, a claim taken during the call", 6, 6, 6, under, changed, true},
		{"under it, unchanged", 6, 6, 6, under, under, false},
		{"the answer under its limit", 6, 5, 6, at, at, false},
		{"another limit", 6, 2, 2, at, at, false},
		{"PW with no limit", 0, 6, 6, at, at, false},
	} {
		if v := pwLimitVerdict(c.limit, c.held, c.got, c.before, c.after); (v == "") != c.pass {
			t.Errorf("%s: verdict %q, want pass %v", c.name, v, c.pass)
		}
	}
}

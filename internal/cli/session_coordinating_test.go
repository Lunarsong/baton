package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
)

// fakeCoordinating is the fake's session.start coordinating list for an
// agent acting in PA as coordinator: a coordinator with the default
// powers, an Admin only, and a coordinator that holds Admin.
var fakeCoordinating = []api.SessionCoordinating{
	{Workspace: "PA", Coordinator: true, CoordinatorPowers: []string{"close", "review_moves", "reopen", "other_moves", "decisions",
		"questions", "proposals", "pass_wip", "pass_waits", "pass_review", "own_work"}},
	{Workspace: "PB", Admin: true},
	{Workspace: "PC", Coordinator: true, CoordinatorPowers: []string{"close", "decisions"}, Admin: true},
}

// TestSessionStartPrintsCoordinating: baton session start keeps
// session.start's coordinating as the server sent it in --json, and in
// words prints one line per workspace, so an agent knows what it may do
// for people before acting.
func TestSessionStartPrintsCoordinating(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	r := mustRun(t, "--config-dir", cfg, "--json", "session", "start", "--role", "PA=coordinator")
	var shown struct {
		Coordinating []api.SessionCoordinating `json:"coordinating"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &shown); err != nil || !reflect.DeepEqual(shown.Coordinating, fakeCoordinating) {
		t.Fatalf("session start --json: coordinating %+v (%v)\n%s", shown.Coordinating, err, r.stdout)
	}
	r = mustRun(t, "--config-dir", cfg, "--json=false", "session", "start", "--role", "PA=coordinator", "--replace")
	for _, want := range []string{
		"\nCoordinator in PA: 11 of 15 powers on: close, review_moves, reopen, other_moves, decisions, questions, proposals, pass_wip, pass_waits, pass_review, own_work.\n",
		"\nAdmin in PB: you act for people there whatever the coordinator powers say.\n",
		"\nCoordinator in PC, holding Admin: you act for people there whatever the powers say (2 of 15 on).\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("session start printed no %q:\n%s", strings.TrimSpace(want), r.stdout)
		}
	}
	// An agent that coordinates nowhere prints no such line.
	r = mustRun(t, "--config-dir", cfg, "--json=false", "session", "start", "--role", "PA=implementer", "--replace")
	if strings.Contains(r.stdout, "Coordinator in") || strings.Contains(r.stdout, "Admin in") {
		t.Errorf("session start as implementer printed a coordinator line:\n%s", r.stdout)
	}
}

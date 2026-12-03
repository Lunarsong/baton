package workflow

import (
	"slices"
	"testing"
)

// TestFlowSettings (BAT-D50 B): a new workspace's Basic config turns
// claim_moves and release_moves_back on; absent, as in a workspace made
// before them, they read off. flow_checks reads warn unless off, and has
// no refuse. behind_check_after_h reads 24 h and 4 h unless set, and
// done_words adds to Baton's own.
func TestFlowSettings(t *testing.T) {
	b := Basic()
	if !b.ClaimMovesOn() || !b.ReleaseMovesBackOn() || !b.FlowChecksOn() {
		t.Fatalf("Basic: claim_moves %v, release_moves_back %v, flow_checks on %v", b.ClaimMovesOn(), b.ReleaseMovesBackOn(), b.FlowChecksOn())
	}
	var old Config
	if old.ClaimMovesOn() || old.ReleaseMovesBackOn() || !old.FlowChecksOn() {
		t.Fatal("a config without the settings: claim_moves and release_moves_back read off, flow_checks warn")
	}
	if old.BehindCheckAfterOf(false) != 24*3600*1000 || old.BehindCheckAfterOf(true) != 4*3600*1000 {
		t.Fatalf("check delays: %d, %d", old.BehindCheckAfterOf(false), old.BehindCheckAfterOf(true))
	}
	set := Config{BehindCheckAfterH: &BehindCheckAfterH{SaidDone: 2}, DoneWords: []string{" Released ", "merged"}}
	if set.BehindCheckAfterOf(true) != 2*3600*1000 || set.BehindCheckAfterOf(false) != 24*3600*1000 {
		t.Fatal("said_done 2 h, not_moved absent")
	}
	if w := set.DoneWordsOf(); len(w) != len(DoneWordsSeed)+1 || !slices.Contains(w, "released") {
		t.Fatalf("done words: %v", w)
	}
	for _, bad := range []Config{{FlowChecks: "refuse"}, {BehindCheckAfterH: &BehindCheckAfterH{SaidDone: 721}}, {DoneWords: []string{" "}}} {
		cfg := Basic()
		cfg.FlowChecks, cfg.BehindCheckAfterH, cfg.DoneWords = bad.FlowChecks, bad.BehindCheckAfterH, bad.DoneWords
		if vs := Validate(cfg); len(vs) != 1 {
			t.Errorf("%+v: %v, want one violation", bad, vs)
		}
	}
}

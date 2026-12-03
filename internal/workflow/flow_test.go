package workflow

import (
	"slices"
	"testing"
)

// TestFlowSettings (BAT-D50 B): a new workspace's Basic config turns
// claim_moves and release_moves_back on; absent, as in a workspace made
// before them, they read off. flow_checks reads warn unless off, and has
// no refuse. behind_check_after_h reads 24 h unless set, and a said-done
// ticket's Check row is off unless said_done is set. done_words adds to
// Baton's own, which leave out bare "live".
func TestFlowSettings(t *testing.T) {
	b := Basic()
	if !b.ClaimMovesOn() || !b.ReleaseMovesBackOn() || !b.FlowChecksOn() {
		t.Fatalf("Basic: claim_moves %v, release_moves_back %v, flow_checks on %v", b.ClaimMovesOn(), b.ReleaseMovesBackOn(), b.FlowChecksOn())
	}
	var old Config
	if old.ClaimMovesOn() || old.ReleaseMovesBackOn() || !old.FlowChecksOn() {
		t.Fatal("a config without the settings: claim_moves and release_moves_back read off, flow_checks warn")
	}
	if old.BehindCheckAfterOf(false) != 24*3600*1000 || old.SaidDoneCheckOn() || b.SaidDoneCheckOn() {
		t.Fatalf("check delays: not_moved %d, said-done row on %v, Basic's %v", old.BehindCheckAfterOf(false), old.SaidDoneCheckOn(), b.SaidDoneCheckOn())
	}
	if slices.Contains(DoneWordsSeed, "live") {
		t.Fatal(`Baton's done words hold bare "live", which says other things too`)
	}
	set := Config{BehindCheckAfterH: &BehindCheckAfterH{SaidDone: 2}, DoneWords: []string{" Released ", "merged"}}
	if !set.SaidDoneCheckOn() || set.BehindCheckAfterOf(true) != 2*3600*1000 || set.BehindCheckAfterOf(false) != 24*3600*1000 {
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

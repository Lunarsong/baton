package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// A round's document checks find a planted fault (R366), as
// TestChecksReadOneSnapshot plants a write: the end verdict counts the
// rounds that ran them, so a round that counted the checks without running
// them would pass every round. Here a sound document passes the round's
// call, and one whose current version is past its last version fails it,
// naming doc_versions_chain, on both engines.
func TestDocChecksFindAPlantedFault(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		var made api.DocAck
		w.Lead().Call("doc.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "fault-doc", "title": "Guest checkout",
			"text": "# Guest checkout\n\n## Flow\n\nPay as a guest.\n"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		s := &soak{app: w.App, checks: map[string]int{}}
		round := func() []error { return s.snapshot(ctx, func(q queryer) []error { return s.checkDocs(ctx, q) }) }
		if errs := round(); len(errs) != 0 {
			t.Fatalf("with %s sound, the round's document checks report %v; want nothing", made.Doc, errs)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE document SET current_version = current_version + 1"); err != nil {
			t.Fatal(err)
		}
		if errs := round(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "doc_versions_chain") {
			t.Errorf("with %s's current version past its last, the round's document checks report %v; want doc_versions_chain", made.Doc, errs)
		}
		if n := s.checks[docChecksRan]; n != 2 {
			t.Errorf("the rounds counted %d runs of the document checks, want 2", n)
		}
	})
}

package ticket_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestArcBriefsSteps (R465, R472): ArcBriefs names each ticket's nearest
// arc, an arc's own key for an arc, and nothing for a ticket in no arc or
// a key of no ticket of the workspace; its brief counts the plan's live
// steps, a dropped one left out, and those done, as the project page's
// planCounts does. Each named ticket's type and state come with it.
// Guard arc_briefs_steps.
func TestArcBriefsSteps(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		settle := func(id, state string, extra body) {
			t.Helper()
			b := body{"expected_version": 1, "state": state}
			for k, v := range extra {
				b[k] = v
			}
			w.lead.Call("item.update", apitest.P{"key": f.arc, "id": id}, b).WantStatus(t, http.StatusOK)
		}
		settle(f.b, api.ItemDone, nil)
		settle(f.d, api.ItemDropped, body{"reason": "The plan was rewritten."})
		loose := w.create(w.lead, apitest.PA, nil)
		got, err := ticket.ArcBriefs(context.Background(), w.Store().R, w.WS(apitest.PA),
			[]string{f.child, f.arc, loose, apitest.PA + "-999", "QA-1", f.child})
		if err != nil {
			t.Fatal(err)
		}
		if want := map[string]string{f.child: f.arc, f.arc: f.arc}; !reflect.DeepEqual(got.Of, want) {
			t.Errorf("Of = %v; want %v", got.Of, want)
		}
		child := w.get(w.lead, f.child, nil).Ticket
		if got.Types[f.child] != child.Type || got.States[f.child] != child.State || got.Types[f.arc] != "arc" || got.Types[loose] == "" {
			t.Errorf("types %v, states %v; want %s's %s in %s, the arc's arc, the loose ticket's type", got.Types, got.States, f.child, child.Type, child.State)
		}
		want := []api.ArcBrief{{Key: f.arc, Title: "Checkout redesign", Steps: 3, StepsDone: 1}}
		if !reflect.DeepEqual(got.Briefs, want) {
			t.Errorf("Briefs = %+v; want %+v (four steps, one dropped, one done)", got.Briefs, want)
		}
	})
}

// TestArcBriefsParent (R465, R472): an effort's brief names the arc it
// sits in, and the list carries that arc's brief too, after the arcs the
// tickets name, each once, though no ticket names it; a ticket under a
// parent that is no arc has the arc above that. A title past 80
// characters is cut and marked. Guard arc_briefs_parent.
func TestArcBriefsParent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		long := strings.Repeat("Gift cards and receipts ", 5)
		project := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout"})
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": long, "parent": project})
		mid := w.create(w.lead, apitest.PA, body{"title": "Gift card work", "parent": effort})
		leaf := w.create(w.lead, apitest.PA, body{"title": "Totals", "parent": mid})
		read := func(keys ...string) ticket.ArcsOf {
			t.Helper()
			got, err := ticket.ArcBriefs(context.Background(), w.Store().R, w.WS(apitest.PA), keys)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		cut := []rune(long)[:api.ArcBriefTitleMax]
		effortBrief := api.ArcBrief{Key: effort, Title: string(cut), Parent: project, Truncated: true}
		projectBrief := api.ArcBrief{Key: project, Title: "Checkout"}
		got := read(leaf)
		if got.Of[leaf] != effort || !reflect.DeepEqual(got.Briefs, []api.ArcBrief{effortBrief, projectBrief}) {
			t.Errorf("a ticket in an effort: Of %v, Briefs %+v; want %s, then the effort and its project", got.Of, got.Briefs, effort)
		}
		got = read(project, leaf, effort)
		want := map[string]string{project: project, leaf: effort, effort: effort}
		if !reflect.DeepEqual(got.Of, want) || !reflect.DeepEqual(got.Briefs, []api.ArcBrief{projectBrief, effortBrief}) {
			t.Errorf("the project named first: Of %v, Briefs %+v; want %v, then the project and the effort, once each", got.Of, got.Briefs, want)
		}
		if got := read(); len(got.Of) != 0 || len(got.Briefs) != 0 {
			t.Errorf("no keys: %+v; want nothing", got)
		}
	})
}

// TestBoardArcs (R465): board.get's cards name their nearest arc by key,
// and the board lists each of those arcs once, with each effort's parent
// though no card sits in it directly; a board with no card in an arc
// lists none. Guard board_arcs.
func TestBoardArcs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		board := func() api.BoardGetOut {
			t.Helper()
			var b api.BoardGetOut
			w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
			return b
		}
		w.create(w.lead, apitest.PA, body{"title": "Loose"})
		if b := board(); len(b.Arcs) != 0 {
			t.Errorf("no card in an arc: arcs %+v; want none", b.Arcs)
		}
		project := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout"})
		effort := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": project})
		inEffort := w.create(w.lead, apitest.PA, body{"title": "Totals", "parent": effort})
		w.create(w.lead, apitest.PA, body{"title": "Receipts", "parent": effort})
		b := board()
		arcOf := map[string]string{}
		for _, col := range b.Columns {
			for _, k := range col.Cards {
				arcOf[k.Key] = k.Arc
			}
		}
		want := []api.ArcBrief{{Key: effort, Title: "Gift cards", Parent: project}, {Key: project, Title: "Checkout"}}
		if arcOf[inEffort] != effort || !reflect.DeepEqual(b.Arcs, want) {
			t.Errorf("cards in an effort: %s's arc %q, arcs %+v; want %s, then %+v", inEffort, arcOf[inEffort], b.Arcs, effort, want)
		}
	})
}

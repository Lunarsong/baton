package ticket

import (
	"context"
	"sort"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// BoardKeep is how long a done or closed ticket stays on the board after
// entering its state (plan section 2).
const BoardKeep = 7 * 24 * time.Hour

// getBoard is board.get: the workflow's states in config order, each with
// its category, its count, its WIP limit (which a move into the column
// meets from slice 2a) and its cards, each marked when its summary is
// behind; done and closed tickets leave it BoardKeep after entering their
// state.
func getBoard(ctx context.Context, c *core.ReadCmd, in *api.BoardGetIn) (*api.BoardGetOut, error) {
	var out *api.BoardGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		cfg := &sp.Config
		out = &api.BoardGetOut{Workspace: sp.Key, ConfigVersion: sp.ConfigVersion, Columns: []api.BoardColumn{}, AsOfSeq: sp.EventSeq}
		visible, args := "t.workspace_id = ?", []any{c.WS}
		var gone []string
		for _, s := range cfg.Workflow.States {
			if s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed {
				gone = append(gone, s.Name)
			}
		}
		// Arcs and documents never reach the board (arcs plan, section 2;
		// R316 A): arcs move in a workflow of their own, on the Arcs page,
		// and documents are read on Docs (OffBoard).
		for _, typ := range cfg.OffBoardTypes() {
			if typ == cfg.ArcType() && guardBoardLeavesArcs.Off() || typ != cfg.ArcType() && guardListsLeaveDocs.Off() {
				continue
			}
			visible += " AND t.type <> ?"
			args = append(args, typ)
		}
		if len(gone) > 0 && !guardBoardHide.Off() {
			visible += " AND (t.state NOT IN (" + placeholders(len(gone)) + ") OR t.state_entered_at > ?)"
			for _, s := range gone {
				args = append(args, s)
			}
			args = append(args, c.Now-BoardKeep.Milliseconds())
		}
		rows, err := q.QueryContext(ctx, "SELECT "+rowColumns+`, COALESCE(e.at, 0), COALESCE(e.actor, '{}') FROM ticket t
			LEFT JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.updated_seq WHERE `+visible, args...)
		if err != nil {
			return err
		}
		type card struct {
			r     *row
			at    int64
			actor string
		}
		var cards []card
		byID := map[string]*row{}
		for rows.Next() {
			var cd card
			cd.r, err = scanRow(rows, &cd.at, &cd.actor)
			if err != nil {
				rows.Close()
				return err
			}
			cards = append(cards, cd)
			byID[cd.r.ID] = cd.r
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := attachVisible(ctx, q, visible, args, byID); err != nil {
			return err
		}
		rank := map[string]int{}
		for i, p := range cfg.Priorities {
			rank[p] = i
		}
		prio := func(p string) int {
			if i, ok := rank[p]; ok {
				return i
			}
			return len(rank)
		}
		sort.Slice(cards, func(i, j int) bool {
			a, b := cards[i].r, cards[j].r
			if pa, pb := prio(a.Priority), prio(b.Priority); pa != pb {
				return pa < pb
			}
			return a.Number < b.Number
		})
		// Each card counts its open waits and names the first in words
		// (slice 2b plan, section 5; slice 2c plan, ruling 18), and says
		// what the viewer owes on it, from the owed source owed.list
		// reads too.
		ids := make([]string, 0, len(cards))
		for _, cd := range cards {
			ids = append(ids, cd.r.ID)
		}
		waits, owed, err := cardWaits(ctx, q, c.WS, c.Actor, ids)
		if err != nil {
			return err
		}
		// R106's flag by its newest reason, and whether the state misses a
		// field it requires (R174, CM2D-G4).
		flags, err := Behind(ctx, q, c.WS, cfg, nil, c.Now)
		if err != nil {
			return err
		}
		summaries, err := loadSummaries(ctx, q, c.WS)
		if err != nil {
			return err
		}
		// Each held card's holder line and lease ring, and the Agents strip
		// (R200; board-3.html).
		held, err := liveClaims(ctx, q, c.WS, c.Now)
		if err != nil {
			return err
		}
		out.Agents, out.AgentsCount = boardAgents(held, cfg)
		// The workspace's limit counts agents' claims only (ruling 3).
		for _, l := range held {
			if !l.Human {
				out.ClaimsHeld++
			}
		}
		// Each card's nearest arc, and whether a pause holds it: paused
		// cards leave their column's count and raise no claim flag (arcs
		// plan, section 0; BAT-D22).
		pw, err := pausedWork(ctx, q, c.WS, cfg)
		if err != nil {
			return err
		}
		pausedIn := map[string]int{}
		// Ruling 21's claim flags, each a badge beside "Not moved".
		claimFlagsOf, err := readClaimFlags(ctx, q, c.WS, cfg, held, pw, c.Now)
		if err != nil {
			return err
		}
		// A duplicate's card names the ticket it went into.
		rs := make([]*row, 0, len(cards))
		for _, cd := range cards {
			rs = append(rs, cd.r)
		}
		dups, err := duplicateOf(ctx, q, c.WS, sp.Key, rs)
		if err != nil {
			return err
		}
		// What is left to do on an approved ticket (BAT-187).
		toDo, err := toDoOf(ctx, q, c.WS, cfg, rs)
		if err != nil {
			return err
		}
		byState := map[string][]api.Card{}
		forYou := map[string]int{}
		for _, cd := range cards {
			r := cd.r
			k := api.Card{Key: r.key(sp.Key), Title: r.Title, Type: r.Type, Priority: r.Priority, Labels: r.Labels,
				Assignees: r.assigneeHandles(), Version: r.Version,
				Changed:       api.Changed{At: cd.at, Seq: r.UpdatedSeq, By: eventActor(cd.actor, true)},
				SummaryBehind: isBehind(r, c.Now), OwedByMe: owed[r.ID].Section, LeanOn: owed[r.ID].LeanOn, ToDo: toDo[r.ID]}
			if f := flags[r.ID]; f != nil {
				k.Behind, k.BehindBy = f.Newest, f.By
			}
			s := summaries[r.ID]
			if s == nil {
				s = emptySummary()
			}
			k.FieldsMissing = len(fieldsMissing(cfg, r, s)) > 0
			if w, ok := waits[r.ID]; ok && w.Open > 0 {
				k.Wait = &api.CardWait{Kind: w.Kind, Target: w.Target, Truncated: w.Truncated}
			}
			if k.OwedByMe != "" {
				forYou[r.State]++
			}
			if len(k.Assignees) == 0 {
				k.Assignees = nil
			}
			if l := held[r.ID]; l != nil {
				k.Holder = cardHolder(l, c.Now)
			}
			setCardFlags(&k, claimFlagsOf[r.ID])
			k.SelfReviewed = r.SelfReviewedSeq > 0
			k.Arc, k.Paused = pw.nearest[r.ID], pw.by[r.ID] != ""
			if k.Paused && !guardPausedOutOfWIP.Off() {
				pausedIn[r.State]++
			}
			k.DuplicateOf = dups[r.ID]
			fitCard(&k)
			byState[r.State] = append(byState[r.State], k)
		}
		for _, s := range cfg.Workflow.States {
			col := api.BoardColumn{State: s.Name, Category: s.Category, Count: len(byState[s.Name]) - pausedIn[s.Name],
				WIP: cfg.Columns[s.Name].WIP, Cards: byState[s.Name], ForYou: forYou[s.Name], Paused: pausedIn[s.Name]}
			if col.Cards == nil {
				col.Cards = []api.Card{}
			}
			out.Columns = append(out.Columns, col)
		}
		// The arcs the cards name, once each, with each effort's parent
		// (R465): the cards carry keys alone.
		if guardBoardArcs.Off() {
			return nil
		}
		var arcs []string
		named := map[string]bool{}
		for _, cd := range cards {
			if a := pw.nearest[cd.r.ID]; a != "" && !named[a] {
				named[a] = true
				arcs = append(arcs, a)
			}
		}
		briefs, err := ArcBriefs(ctx, q, c.WS, arcs)
		out.Arcs = briefs.Briefs
		return err
	})
	return out, err
}

// attachVisible reads the labels and assignees of every ticket the board
// shows, in two queries, with the same condition the board's rows used.
func attachVisible(ctx context.Context, q store.Queryer, visible string, args []any, byID map[string]*row) error {
	if len(byID) == 0 {
		return nil
	}
	lr, err := q.QueryContext(ctx, `SELECT l.ticket_id, l.label FROM ticket_label l
		JOIN ticket t ON t.workspace_id = l.workspace_id AND t.id = l.ticket_id WHERE `+visible, args...)
	if err != nil {
		return err
	}
	for lr.Next() {
		var id, label string
		if err := lr.Scan(&id, &label); err != nil {
			lr.Close()
			return err
		}
		if r := byID[id]; r != nil {
			r.Labels = append(r.Labels, label)
		}
	}
	lr.Close()
	if err := lr.Err(); err != nil {
		return err
	}
	ar, err := q.QueryContext(ctx, `SELECT a.ticket_id, p.id, p.handle FROM ticket_assignee a
		JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
		JOIN actor p ON p.id = a.actor_id WHERE `+visible, args...)
	if err != nil {
		return err
	}
	for ar.Next() {
		var id string
		var a assignee
		if err := ar.Scan(&id, &a.ID, &a.Handle); err != nil {
			ar.Close()
			return err
		}
		if r := byID[id]; r != nil {
			r.Assignees = append(r.Assignees, a)
		}
	}
	ar.Close()
	if err := ar.Err(); err != nil {
		return err
	}
	for _, r := range byID {
		sortRow(r)
	}
	return nil
}

// cardWaits reads, for the tickets named, each one's open waits (their
// count and the first in words) from the wait source, and what the viewer
// owes on it from the owed source, which needs registers and owed.list
// reads too, so a card's For you and the owed lists never disagree (slice
// 2c plan, ruling 18). A server without either source does not start
// (app.New), so a read without one shows none, as a world that binds the
// ticket package alone has it.
func cardWaits(ctx context.Context, q store.Queryer, ws int64, viewer *core.Actor, ids []string) (map[string]api.CardWait, map[string]OwedMark, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	var waits map[string]api.CardWait
	if src := Waits(); src != nil {
		var err error
		if waits, err = src.Counts(ctx, q, ws, ids); err != nil {
			return nil, nil, err
		}
	}
	owing := Owed()
	if owing == nil || viewer == nil {
		return waits, nil, nil
	}
	owed, err := owing.OwedByMe(ctx, q, ws, *viewer, ids)
	if err != nil {
		return nil, nil, err
	}
	return waits, owed, nil
}

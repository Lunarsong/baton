package main

// The find step's part of the soak (find-step plan, appendix B): after
// each round's workers, in one workspace by turns, three agents race to
// file one failure, by one new fingerprint, test and path; a person
// unmerges the ticket the previous round merged; and a person merges the
// race's ticket into an open one. similar_consistent runs after each of
// the three, and each round's snapshot runs it again.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"baton/internal/api"
	"baton/internal/similar"
)

// findRacers is how many agents file the round's failure at once.
const findRacers = 3

// findSoak is the find part's world: per workspace, the race's tickets
// still open, which merges go into, and the one merged last round, which
// this round unmerges.
type findSoak struct {
	seed   uint64
	open   map[string][]string
	merged map[string]string
}

func newFindSoak(seed uint64) *findSoak {
	return &findSoak{seed: seed, open: map[string][]string{}, merged: map[string]string{}}
}

// round runs the round's find operations, returning similar_consistent's
// differences after each.
func (f *findSoak) round(s *soak, ws []*worker, round int) []error {
	ctx := context.Background()
	key := s.wsKeys[round%len(s.wsKeys)]
	var errs []error
	consistent := func(step, detail string) {
		s.checked("find: similar_consistent after " + step)
		if err := similar.Consistent(ctx, s.app.Deps.Store.R, true); err != nil {
			errs = append(errs, fmt.Errorf("find: after %s%s: %w", step, detail, err))
		}
	}
	won := f.race(s, ws, key, round)
	consistent("the racing creates", " in "+key)
	if dup := f.merged[key]; dup != "" {
		delete(f.merged, key)
		if f.move(s, "ticket.transition", dup, map[string]any{"idempotency_key": fmt.Sprintf("find:unmerge:%d", round), "to": "ready",
			"reason": "Not the same failure after all"}) {
			f.open[key] = append(f.open[key], dup)
			s.checked("find: a person's unmerge")
		}
		consistent("an unmerge", " of "+dup)
	}
	if won == "" {
		return errs
	}
	if open := f.open[key]; len(open) > 0 {
		of := open[(round/len(s.wsKeys))%len(open)]
		if f.move(s, "ticket.mark_duplicate", won, map[string]any{"idempotency_key": fmt.Sprintf("find:merge:%d", round), "of": of,
			"reason": "The same failure as " + of}) {
			f.merged[key] = won
			s.checked("find: a person's merge")
		} else {
			f.open[key] = append(f.open[key], won)
		}
		consistent("a merge", " of "+won+" into "+of)
		return errs
	}
	f.open[key] = append(f.open[key], won)
	return errs
}

// race has findRacers agents file one failure at once in workspace key:
// exactly one files it, and each other is refused possible_duplicate
// listing that one. It returns the key filed, or "".
func (f *findSoak) race(s *soak, ws []*worker, key string, round int) string {
	type racer struct {
		w   *worker
		ses session
	}
	var racers []racer
	for _, w := range ws {
		if len(racers) == findRacers {
			break
		}
		if w.slot.human {
			continue
		}
		if ses, ok := s.ensureSession(w); ok {
			racers = append(racers, racer{w, ses})
		}
	}
	signals := map[string]any{"error": map[string]any{"fingerprint": fmt.Sprintf("%016x", f.seed*0x9e3779b97f4a7c15^uint64(round))},
		"tests": []string{fmt.Sprintf("TestRefundRound%d", round)}, "paths": []string{fmt.Sprintf("internal/refund/r%d/total.go", round)}}
	type answer2 struct {
		code string
		body []byte
	}
	answers := make([]answer2, len(racers))
	var wg sync.WaitGroup
	for i, r := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := s.send(context.Background(), r.ses.c, "ticket.create", map[string]string{"ws": key}, map[string]any{
				"idempotency_key": fmt.Sprintf("find:race:%d:%d", round, i), "signals": signals,
				"title":   fmt.Sprintf("Refund total off by a cent, case %d", 10000+round),
				"summary": map[string]any{"goal": "Partial refunds total to the cent."}}) // ready requires a goal: the unmerge's state
			code := s.record("ticket.create", "first", nil, &a)
			var body []byte
			if a.res != nil {
				body = a.res.Body
			}
			answers[i] = answer2{code, body}
		}()
	}
	wg.Wait()
	var won []string
	var listed [][]string
	for i, a := range answers {
		switch a.code {
		case "":
			var out api.TicketCreateOut
			if s.unmarshal("ticket.create", a.body, &out) {
				won = append(won, out.Ticket.Key)
			}
		case "possible_duplicate":
			var p struct {
				Candidates []struct {
					Key string `json:"key"`
				} `json:"candidates"`
			}
			if s.unmarshal("ticket.create", a.body, &p) {
				var keys []string
				for _, c := range p.Candidates {
					keys = append(keys, c.Key)
				}
				listed = append(listed, keys)
			}
		case "cancelled", "transport":
		default:
			s.want("ticket.create", racers[i].w.slot, a.code, nil)
		}
	}
	switch {
	case len(won) > 1:
		s.bad("find: %d racing creates of one fingerprint in %s all filed: %v", len(won), key, won)
		return ""
	case len(won) == 0 && len(listed) > 0:
		s.bad("find: racing creates in %s refused possible_duplicate with none filed: %v", key, listed)
		return ""
	case len(won) == 0:
		return ""
	}
	for _, keys := range listed {
		if !slices.Contains(keys, won[0]) {
			s.bad("find: a racing create in %s refused possible_duplicate listing %v, not %s, which filed", key, keys, won[0])
		}
	}
	if len(listed) > 0 {
		s.checked("find: racing creates of one fingerprint: one filed, the others refused listing it")
	}
	return won[0]
}

// move sends a person's merge or unmerge of ticket key at its version, as
// lead, and reports whether it took effect.
func (f *findSoak) move(s *soak, op, key string, body map[string]any) bool {
	ctx := context.Background()
	g := s.send(ctx, s.lead.c, "ticket.get", map[string]string{"key": key}, nil)
	if code := s.record("ticket.get", "first", nil, &g); code != "" {
		s.bad("find: ticket.get %s: %s", key, code)
		return false
	}
	var t api.TicketGetOut
	if !s.unmarshal("ticket.get", g.res.Body, &t) {
		return false
	}
	body["expected_version"] = t.Ticket.Version
	a := s.send(ctx, s.lead.c, op, map[string]string{"key": key}, body)
	switch code := s.record(op, "first", nil, &a); code {
	case "":
		return true
	case "busy":
		return false
	default:
		raw, _ := json.Marshal(body)
		s.bad("find: %s %s %s: %s: %.300s", op, key, raw, code, a.res.Body)
		return false
	}
}

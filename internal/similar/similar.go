// Package similar is the find step's ranker (find-step plan, sections 3
// and 4; appendix H): terms and fingerprints, the derived tables
// (ticket_profile, ticket_signal, similar_pair), ticket.similar,
// similar.dismiss and similar.stats, and the not_duplicate FYI rows. It
// implements ticket's Finder, which app wires. Ranking is in Go, so both
// engines agree byte for byte.
package similar

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Module returns the package's plug-in for internal/app: ticket.similar,
// similar.dismiss and similar.stats.
func Module() deps.Module {
	return deps.Module{Name: "similar", Bind: bind, Start: start}
}

func bind(r *registry.Registry, d deps.Deps) {
	core.BindRead(r, "ticket.similar", similarRead(d.Logger))
	core.BindWrite(r, "similar.dismiss", core.Write[api.SimilarDismissIn, struct{}, api.SimilarDismissOut]{Apply: dismiss})
	core.BindRead(r, "similar.stats", stats)
}

// start is the indexer's first-start build, after migrating and before
// serving, under the instance lock (plan section 3): every ticket with no
// profile gets its derived rows, as bookkeeping that writes no event (I1).
func start(ctx context.Context, d deps.Deps) error {
	_, err := Rebuild(ctx, d.Store, true)
	return err
}

// AddReport adds a create's report to an open ticket as a note, through
// ticket's note seam (R434), with its signals as rows of that ticket
// sourced from the note, then marks the ticket's profile (Index). It
// returns the note's id.
func AddReport(c *core.Cmd, to *ticket.Ref, in *api.TicketCreateBody) (entryID string, err error) {
	id, err := ticket.AddReportNote(c, to, in)
	if err != nil {
		return "", err
	}
	if s := in.Signals; s != nil {
		rows := signalRows(s.Paths, errorFP(s.Error), s.Tests, s.Commits, nil)
		if len(rows) > 0 {
			if err := rewrite(c, to.ID, api.SignalSource{Kind: api.SignalFromEntry, ID: id}, rows); err != nil {
				return "", err
			}
		}
	}
	return id, Index(c, to.ID)
}

// Finder is ticket's Finder.
type Finder struct{}

var _ ticket.Finder = Finder{}

func (Finder) Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) ([]api.SimilarRow, int64, error) {
	return Rank(ctx, q, ws, in)
}

func (Finder) Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error) {
	return Rescore(c, in, rows, asOf)
}

func (Finder) Index(c *core.Cmd, ticketID string) error { return Index(c, ticketID) }

func (Finder) RankRelated(ctx context.Context, q store.Queryer, ws int64, key string, work ticket.RelatedWork) (*ticket.RelatedRanked, error) {
	return RankRelated(ctx, q, ws, key, work)
}

func (Finder) Evidence(c *core.Cmd, ref *ticket.Ref, source api.SignalSource, ranked *ticket.RelatedRanked) ([]api.RelatedRow, error) {
	return Evidence(c, ref, source, ranked)
}

func (Finder) AddReport(c *core.Cmd, to *ticket.Ref, in *api.TicketCreateBody) (string, error) {
	return AddReport(c, to, in)
}

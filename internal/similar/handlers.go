package similar

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// EventDismissed is similar.dismiss's event.
const EventDismissed = "similar.dismissed"

// The values of similar_pair.judged.
const (
	JudgedDistinct  = "distinct"
	JudgedDismissed = "dismissed"
)

// similarRead is ticket.similar: the ranking at as_of_seq. Its body is
// never stored or logged.
func similarRead(log *slog.Logger) func(ctx context.Context, c *core.ReadCmd, in *api.TicketSimilarIn) (*api.TicketSimilarOut, error) {
	return func(ctx context.Context, c *core.ReadCmd, in *api.TicketSimilarIn) (*api.TicketSimilarOut, error) {
		if guardSimilarNotLogged.Off() && log != nil {
			log.Info("ticket.similar", "text", in.Body.Text, "error", in.Body.Error, "paths", in.Body.Paths)
		}
		out := &api.TicketSimilarOut{Rows: []api.SimilarRow{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			rows, asOf, err := rankAt(ctx, q, c.WS, in.Body, true)
			if err != nil {
				return err
			}
			out.Rows, out.AsOfSeq = rows, asOf
			return nil
		})
		return out, err
	}
}

// dismiss is similar.dismiss: the pair is no longer suggested. The pair is
// kept as the ticket dismissing and the one it names; a ranking reads the
// pair either way round.
func dismiss(c *core.Cmd, in *api.SimilarDismissIn, _ *struct{}) (*api.SimilarDismissOut, error) {
	ref, err := ticket.LoadRef(c, in.Key)
	if err != nil {
		return nil, err
	}
	other, err := ticket.LoadRef(c, in.Body.Other)
	if p := problem.As(err); err != nil && (p == nil || p.Code != problem.CodeNotFound) {
		return nil, err // the store's, not the reference's
	}
	if err != nil || other.ID == ref.ID {
		return nil, problem.InvalidReference(fmt.Sprintf("other names %s, which is not another ticket of this workspace.", in.Body.Other),
			"Name the other ticket of the pair, in this workspace.")
	}
	c.SetTarget("ticket", ref.ID, ref.Key)
	payload := map[string]any{"ticket": ref.Key, "other": other.Key}
	if in.Body.Reason != "" {
		payload["reason"] = in.Body.Reason
	}
	seq, err := c.Emit(core.EventIn{Type: EventDismissed, ObjectType: "ticket", ObjectID: ref.ID,
		TicketIDs: []string{ref.ID, other.ID}, Payload: payload})
	if err != nil {
		return nil, err
	}
	// Both tickets' rows say an event names them, as their events rebuild.
	for _, id := range []string{ref.ID, other.ID} {
		if err := ticket.Touch(c, id, seq, false); err != nil {
			return nil, err
		}
	}
	// R429: a is the ticket dismissing, b the ticket named.
	a, b := ref.ID, other.ID
	var reason any
	if in.Body.Reason != "" {
		reason = in.Body.Reason
	}
	if err := putPair(c, a, b, JudgedDismissed, nil, reason, seq); err != nil {
		return nil, err
	}
	return &api.SimilarDismissOut{Ticket: api.TicketRef{Key: ref.Key, Version: ref.Version}, Dismissed: other.Key, EventSeq: seq}, nil
}

// putPair writes one judged pair in the command, outside the hash,
// replacing the pair's earlier row of the same judgement.
func putPair(c *core.Cmd, a, b, judged string, because, reason any, seq int64) error {
	if _, err := c.Q.ExecContext(c.Ctx, `DELETE FROM similar_pair WHERE workspace_id = ? AND ticket_a_id = ? AND ticket_b_id = ?
		AND judged = ?`, c.WS, a, b, judged); err != nil {
		return err
	}
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO similar_pair (id, workspace_id, ticket_a_id, ticket_b_id, judged, because, reason,
		actor_id, seq) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, "sp_"+hex.EncodeToString(raw[:]), c.WS, a, b, judged, because, reason, c.Actor.ID, seq)
	return err
}

package proposal

import (
	"fmt"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/identity"
	"baton/internal/problem"
	"baton/internal/store"
)

// CollectWithin is how long after its approval a connection.add proposal's
// enrolment code may be collected (follow-up plan, ruling 7).
const CollectWithin = time.Hour

var guardCollectOnce = guard.Declare("collect_once",
	"an approved connection proposal's enrolment code is issued to every collect, not once, or after its hour")

// collectTarget is what proposal.collect's phases share.
type collectTarget struct {
	r          *row
	connection *connectionRow
}

// collectedPayload is proposal.collected's payload; the code itself is
// recorded by identity's credential.issued, never here.
type collectedPayload struct {
	Key        string `json:"key"`
	Connection string `json:"connection"`
}

// collectHandler is proposal.collect: the proposer's session collects an
// approved connection.add proposal's enrolment code, once, within an hour of
// the approval. The approver never sees the code (ruling 7).
func (m *module) collectHandler() core.Write[api.ProposalCollectIn, collectTarget, api.ProposalCollectOut] {
	return core.Write[api.ProposalCollectIn, collectTarget, api.ProposalCollectOut]{
		Load: func(c *core.Cmd, in *api.ProposalCollectIn) (*collectTarget, error) {
			wsKey, number, ok := core.SplitProposalKey(in.Key)
			if !ok {
				return nil, notFound(in.Key)
			}
			ws, err := core.WorkspaceID(c.Ctx, c.Q, wsKey)
			if store.IsNoRows(err) {
				return nil, notFound(in.Key)
			}
			if err != nil {
				return nil, err
			}
			if err := c.LockWorkspaces([]int64{ws}); err != nil {
				return nil, err
			}
			r, err := byNumber(c.Ctx, c.Q, ws, number)
			if err != nil {
				return nil, err
			}
			// Only its proposer's actor sees it here: anyone else gets
			// the 404 of an unknown proposal.
			if r == nil || r.ProposedBy != c.Actor.ID || (c.Actor.Workspaces != nil && !containsInt(c.Actor.Workspaces, ws)) {
				return nil, notFound(in.Key)
			}
			c.SetTarget(ObjectType, r.ID, r.Key())
			if err := needCreateScope(c, "proposal.collect", r.Operation); err != nil {
				return nil, err
			}
			t := &collectTarget{r: r}
			if r.Operation != "connection.add" {
				p := problem.InvalidReference(fmt.Sprintf("%s proposes %s: only an approved connection.add has an enrolment code to collect.", r.Key(), r.Operation), "")
				p.Field = "key"
				return nil, p
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.ProposalCollectIn, t *collectTarget, v *core.Violations) {
			r := t.r
			switch {
			case r.State != StateApproved:
				v.Add(problem.RequestClosed(fmt.Sprintf("%s is %s: only an approved connection.add has a code to collect.", r.Key(), r.state(c.Now)), r.state(c.Now)))
			case guardCollectOnce.Off():
			case r.CollectedAt != 0:
				v.Add(problem.RequestClosed(fmt.Sprintf("%s's enrolment code was collected already; an admin may issue a new one with connection.reissue_code.", r.Key()), "collected"))
			case r.DecidedAt+CollectWithin.Milliseconds() <= c.Now:
				v.Add(problem.RequestClosed(fmt.Sprintf("%s was approved more than an hour ago, so its code can no longer be collected; an admin may issue one with connection.reissue_code.", r.Key()), "expired"))
			}
		},
		Apply: func(c *core.Cmd, in *api.ProposalCollectIn, t *collectTarget) (*api.ProposalCollectOut, error) {
			r := t.r
			var connectionID string
			err := c.Q.QueryRowContext(c.Ctx, "SELECT object_id FROM event WHERE workspace_id = ? AND seq = ? AND type = 'connection.added'",
				store.InstanceStream, r.ResultSeq).Scan(&connectionID)
			if store.IsNoRows(err) {
				return nil, fmt.Errorf("approved proposal %s names no connection.added at instance seq %d", r.Key(), r.ResultSeq)
			}
			if err != nil {
				return nil, err
			}
			mach, err := connectionByID(c.Ctx, c.Q, connectionID)
			if err != nil {
				return nil, err
			}
			if mach == nil || mach.Revoked {
				return nil, problem.RequestClosed(fmt.Sprintf("The connection %s approved was revoked since.", r.Key()), "revoked")
			}
			code, expires, err := identity.IssueCode(c, connectionID)
			if err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, "UPDATE proposal SET collected_at = ?, version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?",
				c.Now, c.Now, c.Actor.ID, r.ID)
			if err := oneRow(res, err, r.Key()); err != nil {
				return nil, err
			}
			r.Version++
			if _, err := c.Emit(core.EventIn{Stream: r.WS, Type: EventCollected, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
				Payload: collectedPayload{Key: r.Key(), Connection: connectionID}}); err != nil {
				return nil, err
			}
			var seq int64
			if err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND type = 'credential.issued'`,
				store.InstanceStream).Scan(&seq); err != nil {
				return nil, err
			}
			return &api.ProposalCollectOut{Connection: api.ConnectionRef{ID: mach.ID, Version: mach.Version}, EnrolmentCode: code,
				EnrollCommand: fmt.Sprintf("baton enroll --server %s --code %s --host-label %s", m.publicURL, code, mach.HostLabel),
				CodeExpiresAt: expires, EventSeq: seq}, nil
		},
	}
}

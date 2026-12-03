package link

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// A merge's links (find-step plan, section 5; R428): the duplicates link
// from the duplicate to the ticket it goes into, and the duplicate's
// external, relates-to and fixed-by links copied there, each recorded as
// link.added; the unmerge removes them, as link.removed. A merge's links
// are the live ones its command added: their created_seq lies between its
// ticket.merged and its move into duplicate.

// copied are the kinds a merge copies.
var copied = []string{api.LinkExternal, api.LinkRelatesTo, api.LinkFixedBy}

// AddDuplicates adds the duplicates link from dup to of, under the cycle
// check of supersedes and duplicates (I21). It returns the link's id.
func AddDuplicates(c *core.Cmd, dup, of *ticket.Ref) (string, error) {
	if p, err := linkCycle(c, dup, of, api.LinkDuplicates); err != nil || p != nil {
		if p != nil {
			return "", p
		}
		return "", err
	}
	return addLink(c, &link{TicketID: dup.ID, TicketKey: dup.Key, Kind: api.LinkDuplicates, TargetID: of.ID, TargetKey: of.Key})
}

// Copy copies dup's live external, relates-to and fixed-by links onto of,
// dup's end replaced by of's: none between the two, and none of already
// has, relates-to from its other end included. Past of's live links
// (api.LinksLiveMax) the merge is refused, the limit named. It returns how
// many it copied.
func Copy(c *core.Cmd, dup, of *ticket.Ref) (int, error) {
	all, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE l.workspace_id = ? AND l.removed_at IS NULL AND (l.ticket_id = ? OR l.target_ticket_id = ?)
		AND l.kind IN (?, ?, ?) ORDER BY l.created_seq`, c.WS, dup.ID, dup.ID, copied[0], copied[1], copied[2])
	if err != nil {
		return 0, err
	}
	var adds []*link
	for _, l := range all {
		n := &link{TicketID: l.TicketID, TicketKey: l.TicketKey, Kind: l.Kind, TargetID: l.TargetID, TargetKey: l.TargetKey, URL: l.URL, URLKind: l.URLKind}
		if n.TicketID == dup.ID {
			n.TicketID, n.TicketKey = of.ID, of.Key
		}
		if n.TargetID == dup.ID {
			n.TargetID, n.TargetKey = of.ID, of.Key
		}
		if n.TicketID == n.TargetID {
			continue
		}
		var same int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM link WHERE workspace_id = ? AND removed_at IS NULL AND kind = ?
			AND COALESCE(url, '') = ? AND ((ticket_id = ? AND COALESCE(target_ticket_id, '') = ?) OR (kind = ? AND ticket_id = ? AND target_ticket_id = ?))`,
			c.WS, n.Kind, n.URL, n.TicketID, n.TargetID, api.LinkRelatesTo, n.TargetID, n.TicketID).Scan(&same); err != nil {
			return 0, err
		}
		if same == 0 {
			adds = append(adds, n)
		}
	}
	live := map[string]int{}
	for _, n := range adds {
		if _, ok := live[n.TicketID]; !ok {
			var k int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM link WHERE workspace_id = ? AND ticket_id = ? AND removed_at IS NULL",
				c.WS, n.TicketID).Scan(&k); err != nil {
				return 0, err
			}
			live[n.TicketID] = k
		}
		live[n.TicketID]++
		if live[n.TicketID] > api.LinksLiveMax && !guardTooManyLinks.Off() {
			return 0, problem.TooManyLinks(fmt.Sprintf("Merging %s into %s would give %s %d live links, past the %d a ticket may have.",
				dup.Key, of.Key, n.TicketKey, live[n.TicketID], api.LinksLiveMax))
		}
	}
	for _, n := range adds {
		if err := copyFixedBy(c, n); err != nil {
			return 0, err
		}
		if _, err := addLink(c, n); err != nil {
			return 0, err
		}
	}
	return len(adds), nil
}

// RemoveMerged removes the live links a merge added, those created after
// its ticket.merged at mergedSeq and before its move at leftSeq: the
// duplicates link and the copies. It returns how many it removed.
func RemoveMerged(c *core.Cmd, mergedSeq, leftSeq int64) (int, error) {
	all, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE l.workspace_id = ? AND l.removed_at IS NULL AND l.created_seq > ? AND l.created_seq < ?
		AND l.kind IN (?, ?, ?, ?) ORDER BY l.created_seq`, c.WS, mergedSeq, leftSeq, api.LinkDuplicates, copied[0], copied[1], copied[2])
	if err != nil {
		return 0, err
	}
	for _, l := range all {
		if err := removeLink(c, l); err != nil {
			return 0, err
		}
	}
	return len(all), nil
}

// addLink records link.added for l and writes its row, raising both its
// tickets' updated_seq, as link.add does.
func addLink(c *core.Cmd, l *link) (string, error) {
	l.ID, l.Version = clock.NewID(IDPrefix), 1
	ids := []string{l.TicketID}
	if l.TargetID != "" {
		ids = append(ids, l.TargetID)
	}
	aud, err := audience(c, ids)
	if err != nil {
		return "", err
	}
	seq, err := c.Emit(core.EventIn{Type: EventAdded, ObjectType: ObjectType, ObjectID: l.ID, VersionAfter: 1, TicketIDs: ids,
		Payload: addedPayload{Ticket: l.TicketKey, Kind: l.Kind, Target: l.TargetKey, URL: l.URL, URLKind: l.URLKind}, Audience: aud})
	if err != nil {
		return "", err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO link (id, workspace_id, ticket_id, kind, target_ticket_id, url, url_kind,
		created_seq, version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		l.ID, c.WS, l.TicketID, l.Kind, nullString(l.TargetID), nullString(l.URL), nullString(l.URLKind), seq, c.Now, c.Actor.ID,
		c.Now, c.Actor.ID); err != nil {
		return "", err
	}
	for _, id := range ids {
		if err := ticket.Touch(c, id, seq, false); err != nil {
			return "", err
		}
	}
	return l.ID, nil
}

// removeLink records link.removed for l and marks its row removed,
// raising both its tickets' updated_seq, as link.remove does.
func removeLink(c *core.Cmd, l *link) error {
	ids := []string{l.TicketID}
	if l.TargetID != "" && l.TargetID != l.TicketID {
		ids = append(ids, l.TargetID)
	}
	aud, err := audience(c, ids)
	if err != nil {
		return err
	}
	seq, err := c.Emit(core.EventIn{Type: EventRemoved, ObjectType: ObjectType, ObjectID: l.ID, VersionAfter: l.Version + 1, TicketIDs: ids,
		Payload: removedPayload{Ticket: l.TicketKey, Kind: l.Kind, Target: l.TargetKey, URL: l.URL, URLKind: l.URLKind}, Audience: aud})
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE link SET removed_at = ?, removed_by = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND removed_at IS NULL AND version = ?`, c.Now, c.Actor.ID, c.Now, c.Actor.ID, c.WS, l.ID, l.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("link %s: the conditional update changed %d rows under the lock", l.ID, n)
	}
	for _, id := range ids {
		if err := ticket.Touch(c, id, seq, false); err != nil {
			return err
		}
	}
	return nil
}

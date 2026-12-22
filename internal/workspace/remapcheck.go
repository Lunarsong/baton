package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"baton/internal/store"
	"baton/internal/workflow"
)

// ticketStatesKnown is ticket_state_known (slice 2d plan, section 3):
// every ticket's state is a state of its workspace's config, so a removed
// state never strands one. Each ticket is judged in its own type's
// workflow (ForType; R323), so a document is in the design workflow's one
// state. An arc's states are its arc workflow's, which the focus's
// arc_state_known judges.
func ticketStatesKnown(ctx context.Context, q store.Queryer) error {
	if guardTicketStateKnown.Off() {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT w.key, w.config, t.number, t.type, t.state FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		ORDER BY w.key, t.number`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var p problems
	configs := map[string]*workflow.Config{}
	for rows.Next() {
		var key, raw, typ, state string
		var number int64
		if err := rows.Scan(&key, &raw, &number, &typ, &state); err != nil {
			return err
		}
		cfg := configs[key]
		if cfg == nil {
			cfg = &workflow.Config{}
			if json.Unmarshal([]byte(raw), cfg) != nil {
				continue // replayConfigs reports a config that does not decode
			}
			configs[key] = cfg
		}
		if typ == cfg.ArcType() {
			continue
		}
		if _, ok := cfg.ForType(typ).StateByName(state); !ok {
			p.add("%s-%d is in %q, which the workspace's config does not have", key, number, state)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return p.err()
}

// remapsFollowChanges checks that each ticket.state_remapped follows, in
// the same command, the config.changed of its config_version: the last
// config.changed before it in its workspace has that version, the same
// time and the same actor (slice 2d plan, section 3). Only config.change
// records a remap.
func remapsFollowChanges(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT r.workspace_id, r.seq, r.at, r.actor_id, r.payload,
		COALESCE((SELECT c.seq FROM event c WHERE c.workspace_id = r.workspace_id AND c.type = ? AND c.seq < r.seq ORDER BY c.seq DESC LIMIT 1), 0)
		FROM event r WHERE r.type = 'ticket.state_remapped' ORDER BY r.workspace_id, r.seq`, EventConfigChanged)
	if err != nil {
		return err
	}
	type remap struct {
		ws, seq, at, changed int64
		actor, payload       string
	}
	var list []remap
	for rows.Next() {
		var r remap
		if err := rows.Scan(&r.ws, &r.seq, &r.at, &r.actor, &r.payload, &r.changed); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(list) == 0 {
		return nil
	}
	type place struct{ ws, seq int64 }
	type change struct {
		at, configVersion int64
		actor             string
	}
	changes := map[place]change{}
	crows, err := q.QueryContext(ctx, "SELECT workspace_id, seq, at, actor_id, payload FROM event WHERE type = ?", EventConfigChanged)
	if err != nil {
		return err
	}
	defer crows.Close()
	for crows.Next() {
		var at place
		var c change
		var payload string
		if err := crows.Scan(&at.ws, &at.seq, &c.at, &c.actor, &payload); err != nil {
			return err
		}
		var ch struct {
			ConfigVersion int64 `json:"config_version"`
		}
		_ = json.Unmarshal([]byte(payload), &ch)
		c.configVersion = ch.ConfigVersion
		changes[at] = c
	}
	if err := crows.Err(); err != nil {
		return err
	}
	var p problems
	for _, r := range list {
		var pl struct {
			Key           string `json:"key"`
			ConfigVersion int64  `json:"config_version"`
		}
		_ = json.Unmarshal([]byte(r.payload), &pl)
		if r.changed == 0 {
			p.add("ticket.state_remapped at seq %d (%s) follows no config.changed", r.seq, pl.Key)
			continue
		}
		ch, ok := changes[place{r.ws, r.changed}]
		if !ok {
			return fmt.Errorf("config.changed at seq %d: %w", r.changed, sql.ErrNoRows)
		}
		if ch.configVersion != pl.ConfigVersion || ch.at != r.at || ch.actor != r.actor {
			p.add("ticket.state_remapped at seq %d (%s, config_version %d) does not follow, in its command, the config.changed at seq %d (config_version %d)",
				r.seq, pl.Key, pl.ConfigVersion, r.changed, ch.configVersion)
		}
	}
	return p.err()
}

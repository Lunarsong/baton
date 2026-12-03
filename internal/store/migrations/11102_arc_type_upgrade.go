package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
)

// The arc type's name (arcs plan, ruling 9; R260): a workspace whose
// config names a type arc, with tickets of it, and has no arc_type is
// marked in arc_type_upgrade, and nothing else changes; a migration writes
// no event (I1). The first start gives each marked workspace the first free
// arc type, arc-2, arc-3 and so on, with the config.changed its config's
// replay reads, and clears the mark (internal/focus, arc_type.upgrade). It
// is a Go migration so that the config's JSON reads alike on both engines.
func init() { registerWithDown(11102, arcTypeUpgradeUp, arcTypeUpgradeDown) }

func arcTypeUpgradeUp(ctx context.Context, tx *sql.Tx, _ Engine) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE arc_type_upgrade (workspace_id BIGINT NOT NULL PRIMARY KEY)`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT w.id, w.config FROM workspace w
		WHERE EXISTS (SELECT 1 FROM ticket t WHERE t.workspace_id = w.id AND t.type = 'arc') ORDER BY w.id`)
	if err != nil {
		return err
	}
	var marked []int64
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		var cfg struct {
			Types   []string `json:"types"`
			ArcType string   `json:"arc_type"`
		}
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			rows.Close()
			return fmt.Errorf("workspace %d: config: %w", id, err)
		}
		if cfg.ArcType == "" && slices.Contains(cfg.Types, "arc") {
			marked = append(marked, id)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range marked {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO arc_type_upgrade (workspace_id) VALUES (%d)`, id)); err != nil {
			return err
		}
	}
	return nil
}

func arcTypeUpgradeDown(ctx context.Context, tx *sql.Tx, _ Engine) error {
	_, err := tx.ExecContext(ctx, `DROP TABLE arc_type_upgrade`)
	return err
}

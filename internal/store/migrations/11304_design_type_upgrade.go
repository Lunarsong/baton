package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// The design type's name (design-docs plan, section 3; R316 H, R322): a
// workspace with tickets of the type design and no design_type is marked
// in design_type_upgrade, whatever types its config names, since a config
// that dropped the type, or names none, keeps those tickets; nothing else
// changes, and a migration writes no event (I1). The first start gives each
// marked workspace the first free design type, design-2, design-3 and so
// on, with the config.changed its config's replay reads, and clears the
// mark (internal/doc, design_type.upgrade). It is a Go migration so that
// the config's JSON reads alike on both engines, as 11102's arc type is.
func init() { registerWithDown(11304, designTypeUpgradeUp, designTypeUpgradeDown) }

func designTypeUpgradeUp(ctx context.Context, tx *sql.Tx, _ Engine) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE design_type_upgrade (workspace_id BIGINT NOT NULL PRIMARY KEY)`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT w.id, w.config FROM workspace w
		WHERE EXISTS (SELECT 1 FROM ticket t WHERE t.workspace_id = w.id AND t.type = 'design') ORDER BY w.id`)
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
			DesignType string `json:"design_type"`
		}
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			rows.Close()
			return fmt.Errorf("workspace %d: config: %w", id, err)
		}
		if cfg.DesignType == "" {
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
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO design_type_upgrade (workspace_id) VALUES (%d)`, id)); err != nil {
			return err
		}
	}
	return nil
}

func designTypeUpgradeDown(ctx context.Context, tx *sql.Tx, _ Engine) error {
	_, err := tx.ExecContext(ctx, `DROP TABLE design_type_upgrade`)
	return err
}

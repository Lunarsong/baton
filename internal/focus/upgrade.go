package focus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The arc type's upgrade (arcs plan, ruling 9; R260, R262). Migration 11102
// marks each workspace whose config names a type arc, with tickets of it,
// and no arc_type. Before the server serves, arc_type.upgrade gives each
// one, as the system, the first free arc type, writing the config.changed
// its config's replay reads through config.change's own writer, and clears
// its mark, in one transaction. It never goes through config.change's
// rules, so arc_type_in_use does not stop it; it changes nothing else.

// ConfigWriter records a workspace's next config, cfg, at config_version
// from+1 with its config.changed, and returns the event's seq:
// workspace.WriteConfig, which app sets, since focus imports no workspace
// (arcs plan, section 10).
type ConfigWriter func(c *core.Cmd, key string, from int64, cfg workflow.Config) (int64, error)

var configWriter atomic.Pointer[ConfigWriter]

// UseConfigWriter sets the writer arc_type.upgrade calls; nil removes it.
func UseConfigWriter(f ConfigWriter) {
	if f == nil {
		configWriter.Store(nil)
		return
	}
	configWriter.Store(&f)
}

// upgradeArcTypes runs arc_type.upgrade in each marked workspace, at start.
func upgradeArcTypes(ctx context.Context, e *core.Engine, st *store.Store) error {
	rows, err := st.R.QueryContext(ctx, `SELECT w.key FROM arc_type_upgrade u JOIN workspace w ON w.id = u.workspace_id ORDER BY w.key`)
	if err != nil {
		return err
	}
	var marked []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		marked = append(marked, k)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, ws := range marked {
		if _, err := e.ExecuteAs(ctx, "arc_type.upgrade", core.System(""), &api.ArcTypeUpgradeIn{WS: ws}); err != nil {
			errs = append(errs, fmt.Errorf("arc_type.upgrade in %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}

// upgradeArcType is arc_type.upgrade: it clears the workspace's mark and,
// while its config has no arc_type, sets the first free one.
func upgradeArcType(c *core.Cmd, _ *api.ArcTypeUpgradeIn, _ *struct{}) (*api.ArcTypeUpgradeOut, error) {
	res, err := c.Q.ExecContext(c.Ctx, "DELETE FROM arc_type_upgrade WHERE workspace_id = ?", c.WS)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return &api.ArcTypeUpgradeOut{}, err
	}
	var raw string
	var version int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT config, config_version FROM workspace WHERE id = ?", c.WS).Scan(&raw, &version); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %s: config: %w", c.WSKey, err)
	}
	if cfg.ArcTypeName != "" {
		return &api.ArcTypeUpgradeOut{}, nil
	}
	write := configWriter.Load()
	if write == nil {
		return nil, errors.New("arc_type.upgrade has no config writer: app sets it with focus.UseConfigWriter")
	}
	cfg.ArcTypeName = freeArcType(cfg.Types)
	seq, err := (*write)(c, c.WSKey, version, cfg)
	if err != nil {
		return nil, err
	}
	return &api.ArcTypeUpgradeOut{ArcType: cfg.ArcTypeName, ConfigVersion: version + 1, EventSeq: seq}, nil
}

// freeArcType is the first of arc-2, arc-3 and so on that names none of
// types.
func freeArcType(types []string) string {
	for n := 2; ; n++ {
		if name := fmt.Sprintf("%s-%d", workflow.ArcTypeDefault, n); !slices.Contains(types, name) {
			return name
		}
	}
}

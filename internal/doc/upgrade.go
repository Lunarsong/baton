package doc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/workflow"
)

// The design type's upgrade (design-docs plan, section 3; appendix A2;
// R321), as the arc type's (internal/focus, upgrade.go). Migration 11304
// marks each workspace with tickets of the type design and no design_type
// in its config. Before the server serves, design_type.upgrade gives each
// one, as the system, the first free design type, writing the
// config.changed its config's replay reads through config.change's own
// writer, and clears its mark, in one transaction. It never goes through
// config.change's rules, so design_type_in_use does not stop it. It
// changes nothing else: the old tickets keep the type design, now a type
// of their own, and no document is made.

// ConfigWriter records a workspace's next config, cfg, at config_version
// from+1 with its config.changed, and returns the event's seq:
// workspace.WriteConfig, which app sets, since doc imports no workspace.
type ConfigWriter func(c *core.Cmd, key string, from int64, cfg workflow.Config) (int64, error)

var configWriter atomic.Pointer[ConfigWriter]

// UseConfigWriter sets the writer design_type.upgrade calls; nil removes
// it.
func UseConfigWriter(f ConfigWriter) {
	if f == nil {
		configWriter.Store(nil)
		return
	}
	configWriter.Store(&f)
}

var upgrade = core.Write[api.DesignTypeUpgradeIn, struct{}, api.DesignTypeUpgradeOut]{Apply: upgradeDesignType}

// upgradeDesignTypes runs design_type.upgrade in each workspace migration
// 11304 marked, at start.
func upgradeDesignTypes(ctx context.Context, d deps.Deps) error {
	rows, err := d.Store.R.QueryContext(ctx, `SELECT w.key FROM design_type_upgrade u JOIN workspace w ON w.id = u.workspace_id ORDER BY w.key`)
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
		if _, err := d.Core.ExecuteAs(ctx, "design_type.upgrade", core.System(""), &api.DesignTypeUpgradeIn{WS: ws}); err != nil {
			errs = append(errs, fmt.Errorf("design_type.upgrade in %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}

// upgradeDesignType is design_type.upgrade: it clears the workspace's
// mark and, while its config has no design_type, sets the first free one.
func upgradeDesignType(c *core.Cmd, _ *api.DesignTypeUpgradeIn, _ *struct{}) (*api.DesignTypeUpgradeOut, error) {
	res, err := c.Q.ExecContext(c.Ctx, "DELETE FROM design_type_upgrade WHERE workspace_id = ?", c.WS)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return &api.DesignTypeUpgradeOut{}, err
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
	if cfg.DesignTypeName != "" {
		return &api.DesignTypeUpgradeOut{}, nil
	}
	write := configWriter.Load()
	if write == nil {
		return nil, errors.New("design_type.upgrade has no config writer: app sets it with doc.UseConfigWriter")
	}
	held, err := ticketTypes(c)
	if err != nil {
		return nil, err
	}
	cfg.DesignTypeName = freeDesignType(cfg, held)
	seq, err := (*write)(c, c.WSKey, version, cfg)
	if err != nil {
		return nil, err
	}
	return &api.DesignTypeUpgradeOut{DesignType: cfg.DesignTypeName, ConfigVersion: version + 1, EventSeq: seq}, nil
}

// ticketTypes is the types the workspace's tickets have, listed in its
// types or not.
func ticketTypes(c *core.Cmd) ([]string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT DISTINCT type FROM ticket WHERE workspace_id = ?", c.WS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// freeDesignType is the first of design-2, design-3 and so on that names
// none of the config's types, is not its arc type, and is no type a
// ticket has (held), as design_type_taken asks (R341).
func freeDesignType(cfg workflow.Config, held []string) string {
	for n := 2; ; n++ {
		if name := fmt.Sprintf("%s-%d", workflow.DesignTypeDefault, n); !slices.Contains(cfg.Types, name) && name != cfg.ArcType() &&
			!slices.Contains(held, name) {
			return name
		}
	}
}

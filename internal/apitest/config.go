package apitest

import (
	"context"
	"encoding/json"
	"net/http"

	"baton/internal/canon"
)

// SetConfig changes workspace ws's config: edit receives the config as JSON
// and changes it in place. In a world built through the real operations it
// goes through config.change by lead, the workspace's admin on the web, at
// the config_version config.get reads, so the config.changed events rebuild
// it; otherwise the stored row is updated, as config.change would leave it.
func (w *World) SetConfig(ws string, edit func(cfg map[string]any)) {
	w.T.Helper()
	if w.Real() {
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		lead := w.Lead()
		lead.Call("config.get", P{"ws": ws}, nil).WantStatus(w.T, http.StatusOK).JSON(w.T, &got)
		edit(got.Config)
		lead.Call("config.change", P{"ws": ws}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(w.T, http.StatusOK)
		return
	}
	w.StoreConfig(ws, edit)
}

// StoreConfig edits workspace ws's stored config in place, past
// config.change's checks and events: for a test of what finds a config the
// operation would never leave.
func (w *World) StoreConfig(ws string, edit func(cfg map[string]any)) {
	w.T.Helper()
	ctx := context.Background()
	var raw string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", ws).Scan(&raw); err != nil {
		w.T.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		w.T.Fatal(err)
	}
	edit(cfg)
	b, err := canon.Marshal(cfg)
	if err != nil {
		w.T.Fatal(err)
	}
	if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?",
		string(b), ws); err != nil {
		w.T.Fatal(err)
	}
}

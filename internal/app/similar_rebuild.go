package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"baton/internal/config"
	"baton/internal/similar"
)

// SimilarRebuild is `baton similar rebuild` (find-step plan, section 3):
// it opens cfg's database under the instance lock, as Migrate does, so it
// runs only while no server does, and rewrites every ticket's profile and
// field-sourced signal rows from their sources (similar.Rebuild), writing
// no event. It returns how many tickets it rebuilt. It never makes a
// database: a SQLite file that is missing is refused.
func SimilarRebuild(ctx context.Context, cfg config.Config) (int, error) {
	if cfg.Engine() == "sqlite" {
		if _, err := os.Stat(cfg.DSN()); errors.Is(err, fs.ErrNotExist) {
			return 0, fmt.Errorf("no database in %s", cfg.Data)
		}
	}
	st, err := OpenStore(ctx, cfg, true)
	if err != nil {
		return 0, err
	}
	defer st.Close()
	if err := st.CheckSchema(ctx); err != nil {
		return 0, err
	}
	return similar.Rebuild(ctx, st, false)
}

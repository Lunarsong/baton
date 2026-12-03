package identity

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// writeSetupLinkFile writes the setup link to path, owner-read-only, through
// a temporary file renamed into place, so a reader never sees half a link.
func writeSetupLinkFile(path, link string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".setup-link-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(link + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func removeFile(log *slog.Logger, path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger(log).Warn("could not remove the setup-link file", "path", path, "err", err)
	}
}

// logSetupLink prints the setup link to the server's log, as plan section 4
// asks: the token sits after "#", so it never reaches a proxy's log. The
// expiry is in local time with its offset, as the log's own time stamps
// are, so the link does not seem to expire as it is printed.
func logSetupLink(log *slog.Logger, link string, expires int64) {
	logger(log).Info("no operator exists yet: open the setup link to create the first one",
		"setup_link", link, "expires", time.UnixMilli(expires).Local().Format(time.RFC3339))
}

// logger is the server's log, or slog's default when none was wired.
func logger(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}

package cli

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

var guardHookRenews = guard.Declare("hook_renews",
	"baton inbox read --hook PostToolUse renews no claim, so an agent's claim lapses while it works")

const (
	// hookRenewEvery is how often the hooks renew the session's claims:
	// at most once a minute, well inside a claim's 15-minute lease.
	hookRenewEvery = time.Minute
	// hookRenewWait bounds the renewal's calls, so a slow server never
	// holds up the agent's tool call.
	hookRenewWait = 3 * time.Second
	// renewMax is the most tickets one claim.renew names.
	renewMax = 20
)

// renewStampFile is the inbox folder's stamp of the hooks' last renewal for
// session d: its modification time is when.
func renewStampFile(d *configDir) string {
	name := d.name
	if name == "" {
		name = "session"
	}
	return filepath.Join(d.path, inboxDir, name+".renewed")
}

// renewHeld renews the live claims of the session the configuration
// directory works as, the session the agent's baton calls use, after an
// agent's tool call: at most once a minute, by the stamp it writes before
// it calls. A claim then lives as long as the agent works, and lapses once
// it stops. The notices its calls bring are kept for a hook to show. It
// prints nothing and never fails: whatever goes wrong, the claims are left
// as they are.
func renewHeld(g *Globals) {
	d, err := g.configDir()
	if err != nil {
		return
	}
	stamp, now := renewStampFile(d), time.Now()
	if fi, err := os.Stat(stamp); err == nil && now.Sub(fi.ModTime()) >= 0 && now.Sub(fi.ModTime()) < hookRenewEvery {
		return
	}
	s, found, err := d.session()
	if err != nil || !found {
		return
	}
	if os.MkdirAll(filepath.Dir(stamp), 0o700) != nil || os.WriteFile(stamp, nil, 0o600) != nil || os.Chtimes(stamp, now, now) != nil {
		return
	}
	c, err := newClient(g, d.path, client.Options{Server: s.Server, CAFile: s.CAFile, Name: clientName(), Token: s.SessionToken})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookRenewWait)
	defer cancel()
	defer func() {
		if got := g.notices.take(); !guardHookNotices.Off() {
			_ = hookNoticesFor(d).keep(got)
		}
	}()
	keys, _, err := heldKeys(ctx, c, s)
	if err != nil {
		return
	}
	for len(keys) > 0 {
		n := min(len(keys), renewMax)
		if _, err := c.Call(ctx, "claim.renew", nil, api.ClaimRenewBody{Tickets: keys[:n]}); err != nil {
			return
		}
		keys = keys[n:]
	}
}

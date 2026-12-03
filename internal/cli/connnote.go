package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"baton/internal/registry"
)

// noteConnectionRead writes one line to w when cred is the connection
// token, sent to event.read or event.list, while the configuration
// directory holds a named session that is live by its own record: a read
// sent with the connection token keeps no session seen, and --session NAME
// sends that session's token instead. No server is asked, so a session
// ended there since its record was written is still named.
func noteConnectionRead(w io.Writer, prog string, cred heldCredential, spec *registry.Spec) {
	if cred.kind != "connection token" || spec.Name != "event.read" && spec.Name != "event.list" {
		return
	}
	names := liveNamed(cred.dir, time.Now().UnixMilli())
	if len(names) == 0 {
		return
	}
	held := "the named session " + names[0] + ": add --session " + names[0] + " to act as it"
	if len(names) > 1 {
		held = "the named sessions " + strings.Join(names, ", ") + ": add --session NAME, such as --session " + names[0] + ", to act as one"
	}
	fmt.Fprintf(w, "%s: it sends the connection token, which keeps no session seen; this configuration directory holds %s\n", prog, held)
}

// liveNamed is the names, in order, of the sessions held in dir under a
// name whose record says they are live: not ended, and not past their
// expiry at now.
func liveNamed(dir string, now int64) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		name, prefixed := strings.CutPrefix(e.Name(), "session-")
		name, suffixed := strings.CutSuffix(name, ".json")
		if !prefixed || !suffixed || e.IsDir() || !sessionName.MatchString(name) {
			continue
		}
		s, _, err := (&configDir{path: dir, name: name}).session()
		if err == nil && s != nil && s.Session.EndedAt == 0 && s.Session.ExpiresAt > now {
			names = append(names, name)
		}
	}
	return names
}

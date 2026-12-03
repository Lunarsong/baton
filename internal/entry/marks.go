package entry

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/lint"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// markHostProblem is the 422 invalid_reference for a body that marks a
// path on a host that is none of the workspace's live connections' and not
// an agent's own (R209, BAT-29), naming the field; nil when every mark's
// host is one, or the write takes no marks.
func markHostProblem(c *core.Cmd, body string) *problem.Problem {
	hosts, ok := c.MarkHosts()
	if !ok || guardMarkHost.Off() {
		return nil
	}
	for _, m := range lint.Marks(body, mdref.Code(body)) {
		if slices.Contains(hosts, m.Host) {
			continue
		}
		fix := "This workspace has no live connection to name: write the path without host:."
		if len(hosts) > 0 {
			fix = "Mark it with one of this workspace's hosts: " + strings.Join(hosts, ", ") + "."
		}
		p := problem.InvalidReference(fmt.Sprintf("The body marks a path on host:%s, which is no live connection's host in %s.", m.Host, c.WSKey), fix)
		p.Field = "body"
		return p
	}
	return nil
}

// storedMarks is the body as stored and the paths it marks: each marked
// home path's account name written as its home variable (R209, 3b). A
// write that takes no marks stores its body as written.
func storedMarks(c *core.Cmd, body string) (string, []api.HostMark) {
	if _, ok := c.MarkHosts(); !ok {
		return body, nil
	}
	stored, marks := lint.StoreMarks(body, mdref.Code(body))
	if len(marks) == 0 {
		return body, nil
	}
	out := make([]api.HostMark, len(marks))
	for i, m := range marks {
		out[i] = api.HostMark{Path: m.Path, Host: m.Host, Home: m.Home, Rules: m.Rules}
	}
	return stored, out
}

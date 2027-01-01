package app_test

import (
	"os/exec"
	"path"
	"sort"
	"strings"
	"testing"
)

// The fixed import graph (plan section 12): each package of the module, by
// its path below the module, and the module packages it may import. guard
// may be imported by every package, since each declares its own guards
// (section 9), so it is left out of the lists below.
//
// Beyond section 12's list, which names neither, store/migrations is the
// store's own sub-package and testenv opens stores and keys its migrated
// template by the migrations (store/migrations); web is the embedded UI
// that app hands the HTTP layer. Three further edges follow from the plan's
// own text: api names problem's codes in each spec's Errors; cli's local
// commands bind config's flags and call check and seed (P10's deliverable),
// and baton attach and baton lint file read and lint a file before it is
// sent (decode and lint; appendix A11's uploads), as --error-file reduces
// an error file to the signature the server computes (similar, find-step
// plan section 4);
// and apitest builds worlds with ids, tokens, a fake clock, core's hooks and search's check,
// their workspaces with the Basic config (workflow).
// core's lint stage reads mdref's code ranges, so a host mark inside code is
// no mark (R209).
// edgetest, the hosting step's fake of Cloudflare in front of a server for
// tests and tools/fakeaccess, reads the API hostname's block list (api).
var allowed = map[string][]string{
	// Leaves: the standard library and third-party modules only.
	"internal/canon":     {},
	"internal/clock":     {},
	"internal/problem":   {},
	"internal/guard":     {},
	"internal/config":    {},
	"internal/lint":      {},
	"internal/watermark": {},
	"internal/mdref":     {},
	"internal/decode":    {},
	"web":                {},

	"internal/store":            {"clock", "store/migrations"},
	"internal/store/migrations": {},
	"internal/registry":         {"problem"},
	"internal/workflow":         {"problem"},
	"internal/check":            {"store", "canon", "mdref"},
	"internal/core":             {"store", "canon", "clock", "problem", "registry", "lint", "watermark", "api", "mdref"},
	"internal/deps":             {"core", "store", "clock", "config", "registry", "check", "watermark"},
	"internal/api":              {"registry", "workflow", "problem"},
	"internal/httpapi":          {"deps", "core", "registry", "api", "problem"},
	"internal/client":           {"api", "problem"},
	"internal/testenv":          {"store", "store/migrations"},
	"internal/edgetest":         {"api"},
	"internal/cli":              {"app", "client", "api", "registry", "config", "check", "seed", "lint", "decode", "mdref", "similar"},
	"internal/outbound":         {"core"},
	"internal/blobstore":        {"outbound", "api"},
	"internal/thumb":            {"decode", "blobstore", "store", "clock"},
	"internal/textstore":        {"core", "store", "api", "lint"},
	// seen keeps session_seq, the touch table of R76, for feed, digest and needs
	// (slice 2d plan, section 10).
	"internal/seen":    {"store"},
	"internal/apitest": {"app", "client", "testenv", "store", "api", "registry", "clock", "config", "problem", "core", "canon", "workflow", "search"},
	"cmd/baton":        {"cli"},
}

// The feature packages: each may import what features may, and between
// them only identity imports auth, seed imports workspace, entry imports
// ticket (slice 2a plan, ruling 8), wait imports ticket, decision imports
// ticket, entry and wait (slice 2b plan, section 10), proposal imports
// identity (follow-up plan, section 10), and entry imports wait, item
// imports ticket and decision, link imports ticket and wait, needs imports
// ticket and the sources it reads, and feed imports auth (slice 2c plan,
// section 10); attach imports ticket and the attachment packages, template
// imports proposal, and redact imports textstore and attach (slice 4 plan,
// section 10), never the reverse; ticket, entry and decision import
// template, which checks a create from a template and imports none of
// them; digest may import ticket, decision, needs, wait, seen and
// identity, and feed may import seen (slice 2d plan, section 10; R173), and entry,
// whose rule says which coordinator hears a question to any person
// (BAT-240), never the reverse. Every feature may import the lint, whose
// rules a workspace's own lint operations, templates and redaction read, and
// mdref, the one reader of attachment: references in markdown, so the
// packages that store text find the references they resolve through
// core.AttachmentRefs (slice 4 plan, ruling 34).
var (
	features = []string{"secevent", "auth", "identity", "proposal", "workspace", "seed", "ticket", "entry", "wait", "decision", "item",
		"link", "needs", "feed", "attach", "template", "redact", "digest", "claim", "notice", "view", "restart", "ratelimit", "focus", "doc",
		"similar", "search", "merge", "assign", "pickup"}
	featureDeps = []string{"deps", "core", "api", "registry", "store", "problem", "workflow", "clock", "canon", "check", "watermark", "lint", "mdref"}
	betweenThem = map[string][]string{"identity": {"auth"}, "seed": {"workspace"}, "entry": {"ticket", "wait", "template", "seen"}, "wait": {"ticket"},
		"decision": {"ticket", "entry", "wait", "template"}, "proposal": {"identity"}, "item": {"ticket", "decision"}, "link": {"ticket", "wait"},
		"needs": {"ticket", "entry", "wait", "decision", "item", "secevent", "identity", "proposal", "claim", "similar", "merge", "seen"}, "feed": {"auth", "seen", "entry"},
		"similar": {"ticket"}, "search": {"ticket"}, "assign": {"ticket", "entry", "similar", "claim"}, "merge": {"ticket", "entry", "wait", "item", "link", "decision", "similar"},
		"attach": {"ticket", "blobstore", "thumb", "decode", "lint", "mdref"}, "template": {"proposal"}, "redact": {"textstore", "attach"},
		"ticket": {"template"},
		// digest reads the proposals owed under Approve (R257), and the
		// related open tickets an agent's replies listed that it has not
		// answered, for may_also_resolve (find-step plan, section 6; R447).
		"digest": {"ticket", "decision", "needs", "wait", "seen", "identity", "proposal", "similar"},
		// Slice 3's packages (slice 3 plan, section 10's new edges; needs
		// reads claim's Check rows, above).
		"claim": {"ticket", "wait"}, "notice": {"claim", "decision", "secevent", "identity"},
		// The arcs step's (arcs plan, section 10; R221 G12): claim and
		// ticket reach the focus only through app's hooks, never an import.
		"focus": {"ticket"},
		// Design documents' (design-docs plan, appendix A5): the things a
		// section names reach doc only through app's reference hook.
		"doc": {"ticket", "attach", "proposal"}}
	toolsMayUse = []string{"app", "api", "client"}
	// toolExtra is what one tool may import beyond toolsMayUse. The soak
	// configures app.New, which takes a config.Config (config); stalls
	// writes through core's hooks and reads its counters (core), as the
	// spike's soak did; runs the invariant checks, since section 12 names
	// the soak among check.Run's callers (check); and makes a fresh
	// PostgreSQL database as the tests do (testenv); and checks
	// similar_consistent after each find operation, which reads the
	// process's postings (similar). fakeaccess runs edgetest's fake of
	// Cloudflare as a command (edgetest).
	toolExtra     = map[string][]string{"tools/soak": {"config", "core", "check", "testenv", "similar", "search"}, "tools/fakeaccess": {"edgetest"}}
	nothingAbove  = []string{"cli", "apitest", "client", "testenv", "edgetest"} // app may not import these
	appExtraLeafs = []string{"web"}
)

func init() {
	for _, f := range features {
		allowed["internal/"+f] = append(append([]string(nil), featureDeps...), betweenThem[f]...)
	}
	// app: everything above it.
	var above []string
	for p := range allowed {
		name := strings.TrimPrefix(p, "internal/")
		if p == "cmd/baton" || contains(nothingAbove, name) {
			continue
		}
		above = append(above, name)
	}
	allowed["internal/app"] = append(above, appExtraLeafs...)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// short names a module package as the lists do: "core" for
// baton/internal/core, "store/migrations", "web", "cmd/baton", "tools/x".
func short(importPath string) string {
	p := strings.TrimPrefix(importPath, "baton/")
	return strings.TrimPrefix(p, "internal/")
}

// TestImportGraph reads every package's imports with go list and fails on
// any edge between the module's packages that the fixed graph does not
// list, and on any package the graph does not place (plan section 12). So
// core imports no feature package, nothing but cli, apitest and tools
// imports app, and features import each other only as listed.
func TestImportGraph(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}", "baton/...").Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	var bad []string
	seen := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		pkg := strings.TrimPrefix(fields[0], "baton/")
		var ok []string
		switch {
		case strings.HasPrefix(pkg, "tools/"):
			ok = append(append([]string(nil), toolsMayUse...), toolExtra[pkg]...)
		default:
			list, placed := allowed[pkg]
			if !placed {
				bad = append(bad, pkg+": not in the fixed import graph; the coordinator places a new package")
				continue
			}
			ok = list
		}
		seen++
		for _, imp := range fields[1:] {
			if !strings.HasPrefix(imp, "baton/") {
				continue
			}
			name := short(imp)
			if name == "guard" || contains(ok, name) {
				continue
			}
			if strings.HasPrefix(pkg, "tools/") && path.Dir(name) == "tools" {
				continue // a tool's own sub-packages
			}
			bad = append(bad, pkg+" imports "+name)
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		t.Error(b)
	}
	if seen < 20 {
		t.Fatalf("only %d packages checked", seen)
	}
	t.Logf("%d packages checked", seen)
}

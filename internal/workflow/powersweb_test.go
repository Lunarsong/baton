package workflow

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// webPowersFile is the web's copy of CoordinatorPowers, which Config's
// Coordinators card reads for its keys, groups, defaults and words.
const webPowersFile = "../../web/src/lib/coordinatorPowers.gen.ts"

// webPowers renders CoordinatorPowers as the web's TypeScript module.
func webPowers() string {
	var b strings.Builder
	b.WriteString("// The coordinator powers, in the Coordinators card's order: each key, its\n")
	b.WriteString("// group, its default and the words that follow \"may now\". Generated from\n")
	b.WriteString("// workflow.CoordinatorPowers (internal/workflow/powers.go); its test\n")
	b.WriteString("// TestCoordinatorPowersWeb pins this file, and with BATON_WRITE_WEB=1\n")
	b.WriteString("// writes it again. Do not edit it by hand.\n")
	b.WriteString("export const COORDINATOR_POWERS = [\n")
	for _, p := range CoordinatorPowers {
		fmt.Fprintf(&b, "  { key: '%s', group: '%s', on: %t, words: '%s' },\n", p.Key, p.Group, p.Default, p.Words)
	}
	b.WriteString("] as const\n\n")
	b.WriteString("/** A coordinator power's key, as the config's coordinators.powers keys it. */\n")
	b.WriteString("export type PowerKey = (typeof COORDINATOR_POWERS)[number]['key']\n\n")
	b.WriteString("/** A group of the card's switches. */\n")
	b.WriteString("export type PowerGroup = (typeof COORDINATOR_POWERS)[number]['group']\n")
	return b.String()
}

// TestCoordinatorPowersWeb pins the web's copy of the powers table to
// CoordinatorPowers, so the card never offers a key the server refuses
// (coordinator_power_unknown) or shows a default the server does not keep.
func TestCoordinatorPowersWeb(t *testing.T) {
	for _, p := range CoordinatorPowers {
		for _, s := range []string{p.Key, p.Group, p.Words} {
			if strings.ContainsAny(s, "'\\\n") {
				t.Fatalf("%s: %q holds a quote, a backslash or a line break, which the web file cannot carry as written", p.Key, s)
			}
		}
	}
	want := webPowers()
	if os.Getenv("BATON_WRITE_WEB") == "1" {
		if err := os.WriteFile(webPowersFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(webPowersFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s differs from CoordinatorPowers; run BATON_WRITE_WEB=1 go test -run TestCoordinatorPowersWeb ./internal/workflow", webPowersFile)
	}
}

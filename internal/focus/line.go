package focus

import (
	"context"
	"fmt"
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// LineKeys is how many arcs the digest's focus line names in Now, and
// among the paused arcs, before it counts the rest (CMA-G6).
const LineKeys = 5

// LineRelease is the release name's size in bytes, encoded, once the
// focus line is over its budget whole (CMA-G6).
const LineRelease = 29

var guardLineFit = guard.Declare("focus_line_fit",
	"the digest's focus line is not cut to its budget, so a long release name, or many arcs paused, passes its 200 bytes")

// Line is f in one line for the digest (arcs plan, section 2; CMA-G6):
// the release's name, Now's arcs by rank, then the paused arcs, each by
// key, each list naming up to LineKeys and counting the rest, as in
// "Release 1.4: PA-20, PA-10 now; PA-30 paused". Over budget bytes,
// encoded less the quotes as core.CutText measures, the release's name is
// cut to LineRelease bytes, then the paused arcs are counted from the
// last, then left out. Before any focus is set it is "".
func Line(f Focus, budget int) string {
	if f.Version == 0 {
		return ""
	}
	release := ""
	if f.Release != nil {
		release = f.Release.Name
	}
	now := make([]string, len(f.Now))
	for i, p := range f.Now {
		now[i] = p.Arc
	}
	paused := make([]string, len(f.Paused))
	for i, p := range f.Paused {
		paused[i] = p.Arc
	}
	shown := min(len(paused), LineKeys)
	line := lineOf(release, now, paused, shown)
	if guardLineFit.Off() || lineLen(line) <= budget {
		return line
	}
	release, _ = core.CutText(release, LineRelease)
	for line = lineOf(release, now, paused, shown); lineLen(line) > budget && shown >= 0; line = lineOf(release, now, paused, shown) {
		shown--
	}
	line, _ = core.CutText(line, budget)
	return line
}

// lineOf words the line with the first shown paused arcs named and the
// rest counted; shown below 0 leaves the paused arcs out.
func lineOf(release string, now, paused []string, shown int) string {
	var b strings.Builder
	if release != "" {
		b.WriteString(release + ": ")
	}
	// An empty Now is filled by loose work (R255).
	if len(now) == 0 {
		b.WriteString(LineLoose)
	} else {
		b.WriteString(listed(now, min(len(now), LineKeys), "now"))
	}
	if len(paused) > 0 && shown >= 0 {
		b.WriteString("; " + listed(paused, shown, "paused"))
	}
	return b.String()
}

// LineLoose is the focus line's Now when Now lists no arc: loose work
// fills it (R255).
const LineLoose = "Now: loose work"

// listed names the first n of at least one key and counts the rest,
// ending in word: "PA-20, PA-10 now", "PA-1, PA-2 and 3 more paused", and
// "4 paused".
func listed(keys []string, n int, word string) string {
	switch {
	case n <= 0:
		return fmt.Sprintf("%d %s", len(keys), word)
	case n < len(keys):
		return fmt.Sprintf("%s and %d more %s", strings.Join(keys[:n], ", "), len(keys)-n, word)
	}
	return strings.Join(keys, ", ") + " " + word
}

// lineLen is a line's size as the digest sends it, less the quotes.
func lineLen(s string) int { return core.EncodedLen(s) - 2 }

// DigestLine is the digest's focus line in ws (digest.UseFocusLine; arcs
// plan, section 2), wired by internal/app: Line of the focus stored, in
// at most budget bytes, and "" before any focus is set.
func DigestLine(ctx context.Context, q store.Queryer, ws int64, budget int) (string, error) {
	s, err := load(ctx, q, ws)
	if err != nil {
		return "", err
	}
	return Line(s.f, budget), nil
}

package api

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestPlaces: a place reads back as it was written, bare or marked; one of
// another form is refused; and only a marked one can be cut.
func TestPlaces(t *testing.T) {
	const hash = "1a2b3c4d5e6f"
	for in, want := range map[string]Place{
		"PA:0":             {},
		"PA:1131":          {Seq: 1131},
		"PA:1131-1a2b3c4d": {Seq: 1131, Mark: "1a2b3c4d"},
	} {
		key, got, ok := ParsePlace(in)
		if !ok || key != "PA" || got != want || "PA:"+got.String() != in {
			t.Errorf("ParsePlace(%q) = %q %+v %v; want %+v", in, key, got, ok, want)
		}
	}
	for _, in := range []string{"", "PA", "PA:", ":5", "PA:-1", "PA:x", "PA:5-", "PA:5-1a2b3c4", "PA:5-1a2b3c4d5", "PA:5-1A2B3C4D", "PA:5-1a2b3c4g"} {
		if _, p, ok := ParsePlace(in); ok {
			t.Errorf("ParsePlace(%q) = %+v; want it refused", in, p)
		}
	}
	at := PlaceAt(1131, hash)
	if at.Mark != "1a2b3c4d" || at.Cut(hash) || !at.Cut("9a2b3c4d5e6f") || !at.Cut("") {
		t.Errorf("PlaceAt = %+v: cut must be of another hash, or none, alone", at)
	}
	if (Place{Seq: 1131}).Cut("9a2b3c4d5e6f") || PlaceAt(0, "").Mark != "" {
		t.Error("a bare place was cut, or event 0 has a mark")
	}
	if got := BarePlaces("PA:1131-1a2b3c4d,PB:77"); got != "PA:1131,PB:77" {
		t.Errorf("BarePlaces = %q", got)
	}
}

// TestPlaceLimits: after takes 50 workspaces at the longest marked form,
// and needs.get's since 200 at nine digits, each URL under 8,000 characters
// as sent.
func TestPlaceLimits(t *testing.T) {
	sent := func(s string) int { return len(s) + 2*strings.Count(s, ":") + 2*strings.Count(s, ",") }
	one := func(digits int) string {
		return strings.Repeat("A", 10) + ":" + strings.Repeat("9", digits) + "-1a2b3c4d"
	}
	list := func(n, digits int) string { return strings.Repeat(","+one(digits), n)[1:] }
	most := func(v any, field string) int {
		f, _ := reflect.TypeOf(v).FieldByName(field)
		n, _ := strconv.Atoi(f.Tag.Get("maxLength"))
		return n
	}
	if s := list(50, 18); len(s) > most(EventListIn{}, "After") || len(s) > most(EventStreamIn{}, "LastEventID") || !regexp.MustCompile(PatternEventCursor).MatchString(s) {
		t.Errorf("the longest after is %d characters, more than its maxLength", len(s))
	}
	if s := list(200, 9); len(s) > most(NeedsGetIn{}, "Since") || sent(s) > 7500 || !regexp.MustCompile(PatternNeedsSince).MatchString(s) {
		t.Errorf("since for 200 workspaces is %d characters, %d as sent", len(s), sent(s))
	}
}

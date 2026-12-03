package namescan

import (
	"reflect"
	"regexp"
	"testing"
)

// Stand-in words with fingerprints of their own (section 7's seeded
// cases). The second has the same length as one of Words, so equal lengths
// share a rolling pass.
var (
	standIn      = "wombat"
	standInLong  = "pangolins"
	standInWords = []Fingerprint{NewFingerprint(standIn), NewFingerprint(standInLong)}
)

// TestMatcherFindsStandIns: every case-insensitive occurrence, inside longer
// names, adjacent and overlapping, at both ends of the input, and nothing
// else.
func TestMatcherFindsStandIns(t *testing.T) {
	m := NewMatcher(standInWords)
	in := "WomBat x_wombatwombat-PANGOLINSpangolins wombet pangolin wombat"
	want := []Match{
		{Offset: 0, Len: 6, Word: 1},
		{Offset: 9, Len: 6, Word: 1},
		{Offset: 15, Len: 6, Word: 1},
		{Offset: 22, Len: 9, Word: 2},
		{Offset: 31, Len: 9, Word: 2},
		{Offset: 57, Len: 6, Word: 1},
	}
	if got := m.Find([]byte(in)); !reflect.DeepEqual(got, want) {
		t.Fatalf("Find = %v, want %v", got, want)
	}
	if m.Contains("wom bat pangolin s") {
		t.Fatal("a split word matched")
	}
	if got := m.Find([]byte("wom")); got != nil {
		t.Fatalf("an input shorter than every word matched: %v", got)
	}
}

// TestMatcherConfirmsBySHA: a window whose rolling hash matches but whose
// SHA-256 does not is never reported.
func TestMatcherConfirmsBySHA(t *testing.T) {
	f := NewFingerprint(standIn)
	f.SHA256 = NewFingerprint("zzzzzz").SHA256
	if got := NewMatcher([]Fingerprint{f}).Find([]byte("a wombat")); got != nil {
		t.Fatalf("a rolling-hash match without its SHA-256 was reported: %v", got)
	}
}

// TestMatcherOverlappingWords: two fingerprints of different lengths that
// match at the same offset are both reported.
func TestMatcherOverlappingWords(t *testing.T) {
	m := NewMatcher([]Fingerprint{NewFingerprint("pangolins"), NewFingerprint("pangol")})
	want := []Match{{Offset: 1, Len: 9, Word: 1}, {Offset: 1, Len: 6, Word: 2}}
	if got := m.Find([]byte("xPangolins")); !reflect.DeepEqual(got, want) {
		t.Fatalf("Find = %v, want %v", got, want)
	}
}

// TestWordsWellFormed: two fingerprints, of the two lengths the scans
// expect, each a hex SHA-256. That they are the two words themselves is the
// one-off conversion tool's TestNameScanFingerprints, while it exists.
func TestWordsWellFormed(t *testing.T) {
	if len(Words) != 2 || Words[0].Len != 7 || Words[1].Len != 9 {
		t.Fatalf("Words = %v", Words)
	}
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for i, w := range Words {
		if !hex.MatchString(w.SHA256) || w.Roll == 0 {
			t.Errorf("Words[%d] is malformed: %v", i, w)
		}
	}
	if NewFingerprint("WOMBAT") != NewFingerprint(standIn) {
		t.Error("a fingerprint depends on case")
	}
}

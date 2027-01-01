package core

import "strings"

// ReadsAs is a handle or a role label as a person reads it: without its
// letter case and what its pattern allows between words, 0 made o, and 1
// and l made i. Two that read the same can be taken for one another.
func ReadsAs(label string) string { return sameToRead.Replace(strings.ToLower(label)) }

var sameToRead = strings.NewReplacer("-", "", "_", "", ".", "", "0", "o", "1", "i", "l", "i")

// ReadsSame says whether a person can take one handle for the other: they
// read the same (ReadsAs), and a dot between two digits counts, so
// build-1.0 is not build-10.
func ReadsSame(a, b string) bool {
	if ReadsAs(a) != ReadsAs(b) {
		return false
	}
	x, y := digitGaps(a), digitGaps(b)
	for i := range x {
		if x[i] != 0 && y[i] != 0 && x[i] != y[i] {
			return false
		}
	}
	return true
}

// digitGaps says what stands before each character that ReadsAs keeps: '1'
// when it is a digit and touches one before it, '.' when a single dot parts
// the two, and 0 for all else.
func digitGaps(label string) []byte {
	digit := func(i int) bool { return i >= 0 && label[i] >= '0' && label[i] <= '9' }
	var out []byte
	for i := range len(label) {
		switch {
		case strings.IndexByte("-_.", label[i]) >= 0:
		case digit(i) && digit(i-1):
			out = append(out, '1')
		case digit(i) && i > 0 && label[i-1] == '.' && digit(i-2):
			out = append(out, '.')
		default:
			out = append(out, 0)
		}
	}
	return out
}

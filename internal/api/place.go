package api

import (
	"strconv"
	"strings"
)

// PlaceMark is how many hex digits of an event's hash a place carries: 32
// bits, so that another event under the same number passes for it once in
// four billion times.
const PlaceMark = 8

// PlacesHeader says how a command line takes the places it is given:
// PlacesMarked when it can leave their marks out for a server that knows
// none. Without it a command line is given bare places.
const (
	PlacesHeader = "Baton-Places"
	PlacesMarked = "marked"
)

// Place is where a reader stands in a workspace's events: the last event it
// has read to, and the mark of that event, the first PlaceMark digits of
// its hash. A server's data may be put back from an older backup by copying
// files, and go on with other events under the same numbers: the mark says
// which of the two a place belongs to, since each event's hash covers those
// before it. A place with no mark is bare: it names a number alone, and
// nothing can be said of the event it was given for.
type Place struct {
	Seq  int64
	Mark string
}

// MarkOf is the mark of the event whose hash is given, "" for none.
func MarkOf(hash string) string { return hash[:min(len(hash), PlaceMark)] }

// PlaceAt is the place at the event numbered seq, whose hash is given.
func PlaceAt(seq int64, hash string) Place { return Place{Seq: seq, Mark: MarkOf(hash)} }

// Cut reports whether p's event is not the one whose hash is given, "" when
// there is no such event: the history p was read from was cut before it. It
// is never true of a bare place.
func (p Place) Cut(hash string) bool { return p.Mark != "" && p.Mark != MarkOf(hash) }

// String is the place without its workspace: 1131-1a2b3c4d, or 1131.
func (p Place) String() string {
	s := strconv.FormatInt(p.Seq, 10)
	if p.Mark != "" {
		s += "-" + p.Mark
	}
	return s
}

// ParsePlace reads one KEY:seq or KEY:seq-mark, as next_after and
// next_since give each workspace's. It holds the parts' form, not the key's.
func ParsePlace(s string) (key string, p Place, ok bool) {
	key, at, ok := strings.Cut(s, ":")
	n, mark, marked := strings.Cut(at, "-")
	seq, err := strconv.ParseInt(n, 10, 64)
	if !ok || key == "" || err != nil || seq < 0 || marked && !isMark(mark) {
		return "", Place{}, false
	}
	return key, Place{Seq: seq, Mark: mark}, true
}

func isMark(s string) bool {
	return len(s) == PlaceMark && strings.Trim(s, "0123456789abcdef") == ""
}

// BarePlaces is a list of places, comma-separated, with their marks left
// out: what a server that knows no marks takes.
func BarePlaces(s string) string {
	parts := strings.Split(s, ",")
	for i, part := range parts {
		if key, p, ok := ParsePlace(part); ok {
			parts[i] = key + ":" + strconv.FormatInt(p.Seq, 10)
		}
	}
	return strings.Join(parts, ",")
}

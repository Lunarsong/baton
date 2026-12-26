package httpapi

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"baton/internal/api"
	"baton/internal/guard"
)

var guardPlacesBare = guard.Declare("places_bare", "a command line that does not say it takes marked places is given them, and an older server then refuses every read from the place it saved")

// takesMarks reports whether the caller may be given marked places. A
// command line keeps the places it is given in files, and may be sent back
// to a server that knows no marks, which refuses them: one that can drop the
// marks then says so with api.PlacesHeader, and one that sends no such header
// gets its places bare. Any other caller is given them marked.
func takesMarks(hc huma.Context) bool {
	return guardPlacesBare.Off() || !strings.HasPrefix(hc.Header("Baton-Client"), "cli/") || hc.Header(api.PlacesHeader) == api.PlacesMarked
}

// withBarePlaces is out with the marks of its places left out: event.list's
// next_after and needs.get's next_since. event.read gives its mark apart, in
// next_mark, which a caller that knows none ignores.
func withBarePlaces(out any) any {
	switch v := out.(type) {
	case *api.EventListOut:
		c := *v
		c.NextAfter = api.BarePlaces(c.NextAfter)
		return &c
	case *api.NeedsGetOut:
		c := *v
		c.NextSince = api.BarePlaces(c.NextSince)
		return &c
	}
	return out
}

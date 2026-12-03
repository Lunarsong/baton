package api_test

import (
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestLinkKindsListed (R452): every type that lists a stored link's kind
// names each kind a link row holds, fixed-by included.
func TestLinkKindsListed(t *testing.T) {
	for _, v := range []any{api.LinkView{}, api.LinkRow{}, api.LinkBrief{}} {
		f, _ := reflect.TypeOf(v).FieldByName("Kind")
		enum := "," + f.Tag.Get("enum") + ","
		for _, k := range []string{api.LinkDuplicates, api.LinkRelatesTo, api.LinkSupersedes, api.LinkFixedBy, api.LinkExternal} {
			if !strings.Contains(enum, ","+k+",") {
				t.Errorf("%T's kind enum %q does not name %s", v, f.Tag.Get("enum"), k)
			}
		}
	}
}

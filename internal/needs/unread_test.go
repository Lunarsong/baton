package needs

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestUnreadEnumNamesEverySection: needs.get's unread enum in the API names
// every section a part a busy server leaves unread holds, Review included.
func TestUnreadEnumNamesEverySection(t *testing.T) {
	f, ok := reflect.TypeOf(api.NeedsGetOut{}).FieldByName("Unread")
	if !ok {
		t.Fatal("NeedsGetOut has no Unread")
	}
	enum := strings.Split(f.Tag.Get("enum"), ",")
	for part, sections := range partSections {
		for _, s := range sections {
			if !slices.Contains(enum, s) {
				t.Errorf("unread's enum %v lacks %s, which part %s holds", enum, s, part)
			}
		}
	}
}

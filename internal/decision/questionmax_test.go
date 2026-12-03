package decision

import (
	"reflect"
	"strconv"
	"testing"

	"baton/internal/api"
)

// TestQuestionMaxIsTheSchemas ties questionMax, which question_cut counts
// to, to the question's maxLength in each body that takes one, so the two
// cannot drift apart.
func TestQuestionMaxIsTheSchemas(t *testing.T) {
	for _, body := range []any{api.DecisionRaiseBody{}, api.DecisionAmendBody{}, api.DecisionRecordBody{}} {
		typ := reflect.TypeOf(body)
		f, ok := typ.FieldByName("Question")
		if !ok {
			t.Fatalf("%s has no Question", typ.Name())
		}
		if n, err := strconv.Atoi(f.Tag.Get("maxLength")); err != nil || n != questionMax {
			t.Errorf("%s.Question's maxLength is %q; questionMax is %d", typ.Name(), f.Tag.Get("maxLength"), questionMax)
		}
	}
}

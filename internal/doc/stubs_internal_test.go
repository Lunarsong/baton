package doc

import (
	"context"
	"errors"
	"testing"

	"baton/internal/problem"
)

// TestStubsRefuse (design-docs plan, appendix A5; R33): the stubs every
// operation not yet built is bound to fail closed, a read and a write
// alike: each answers 500 internal saying its handler is not built, and
// nothing that reads as success.
func TestStubsRefuse(t *testing.T) {
	_, readErr := readStub[struct{}, struct{}]("doc.read")(context.Background(), nil, &struct{}{})
	_, writeErr := writeStub[struct{}, struct{}]("doc.save").Apply(nil, &struct{}{}, &struct{}{})
	for what, err := range map[string]error{"a read stub": readErr, "a write stub": writeErr} {
		var p *problem.Problem
		if !errors.As(err, &p) || p.Code != problem.CodeInternal || p.Detail == "" {
			t.Errorf("%s answered %v, want 500 internal saying its handler is not built", what, err)
		}
	}
}

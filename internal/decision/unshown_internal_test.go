package decision

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// TestNamesIn (BAT-309): a text names a file by its whole name, beside
// punctuation, Markdown's marks and letters of a script written without
// spaces, never as part of a longer name, the longest first.
func TestNamesIn(t *testing.T) {
	for _, c := range []struct {
		text, name string
		at         int
	}{
		{"plan.png", "plan.png", 0},
		{"see plan.png.", "plan.png", 4},
		{"(plan.png)", "plan.png", 1},
		{"_plan.png_ and", "plan.png", 1},
		{"**plan.png**", "plan.png", 2},
		{"`plan.png`", "plan.png", 1},
		{"shots/plan.png", "plan.png", 6},
		{"看plan.png的圖", "plan.png", 3},
		{"floor-plan.png, plan.png", "plan.png", 16},
		{"my floor plan.png", "floor plan.png", 3},
		{"漢字.png", "漢字.png", 0},
		{"floor-plan.png", "plan.png", -1},
		{"old_plan.png", "plan.png", -1},
		{"v1.plan.png", "plan.png", -1},
		{"éplan.png", "plan.png", -1},
		{"plan.png.bak", "plan.png", -1},
		{"plan.pngs", "plan.png", -1},
		{"plan.png_2", "plan.png", -1},
	} {
		at, ok := namesIn(c.text, []string{c.name})[c.name]
		if !ok {
			at = -1
		}
		if at != c.at {
			t.Errorf("%q names %q at %d; want %d", c.text, c.name, at, c.at)
		}
	}
	got := namesIn("old plan.png", []string{"plan.png", "old plan.png"})
	if at, ok := got["old plan.png"]; len(got) != 1 || !ok || at != 0 {
		t.Errorf("old plan.png beside plan.png: %v; want the longer alone", got)
	}
}

// noStatement is a database that may not be asked.
type noStatement struct {
	store.Queryer
	asked int
}

func (q *noStatement) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	q.asked++
	return nil, errors.New("asked")
}

// TestPicturesNotInOptionsAsks (BAT-309): a raise that names no picture's
// file, or has images in an option, asks the database nothing for
// pictures_not_in_options; one that names a file asks once. Guard
// pictures_not_in_options_asks.
func TestPicturesNotInOptionsAsks(t *testing.T) {
	images := []api.DecisionImage{{Image: "attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}}
	for _, c := range []struct {
		context string
		images  []api.DecisionImage
		asked   int
	}{
		{"As in plan.png.", nil, 1},
		{"As in _PLAN.JPEG_", nil, 1},
		{"The receipt rounds per line now.", nil, 0},
		{"Is it a .png or a .gif? See plan.pdf, notes.pngx and Fig. png", nil, 0},
		{"As in plan.png.", images, 0},
	} {
		q := &noStatement{}
		_, err := picturesNotInOptions(&core.Cmd{Ctx: context.Background(), Q: q},
			&row{Question: "Which?", Context: c.context, Options: []api.DecisionOption{{Key: "A", Label: "A", Images: c.images}}}, nil)
		if q.asked != c.asked || (err != nil) != (c.asked > 0) {
			t.Errorf("%q with %d images: %d statements (%v); want %d", c.context, len(c.images), q.asked, err, c.asked)
		}
	}
}

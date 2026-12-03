package attach

import (
	"context"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/blobstore"
)

// freeOnly is a store that answers only its free space.
type freeOnly struct {
	blobstore.Store
	free int64
}

func (f freeOnly) Free(context.Context) (int64, bool, error) { return f.free, true, nil }

// TestFloorCountsUploadsBeingRead (guard storage_floor_staging; review
// round 2, N3): an upload starts only when the floor holds with 25 MB for
// it and for each upload still being read, so uploads read at once never
// take the disk under the floor together.
func TestFloorCountsUploadsBeingRead(t *testing.T) {
	prev := current.Load()
	current.Store(&settings{minFree: 100 << 20, lease: time.Minute})
	t.Cleanup(func() { current.Store(prev) })
	st := freeOnly{free: 100<<20 + api.AttachmentMax + api.AttachmentMax/2}
	ctx := context.Background()
	first, err := stagingFloor(ctx, st)
	if err != nil {
		t.Fatalf("the first upload: %v", err)
	}
	_, err = stagingFloor(ctx, st)
	if err == nil {
		t.Fatal("a second upload read beside the first passed the floor")
	}
	// Review round 3, N1: the disk is above its floor, so the refusal says
	// what the uploads being read would take it under.
	if want := "The attachment store's disk has 137.5 MB free; the uploads being read, this one among them, may write 50.0 MB more (25.0 MB each), " +
		"which would take it under its 100.0 MB floor; nothing was stored."; !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want %q", err, want)
	}
	first()
	again, err := stagingFloor(ctx, st)
	if err != nil {
		t.Fatalf("after the first was read: %v", err)
	}
	again()
	if n := staging.Load(); n != 0 {
		t.Errorf("%d bytes still held", n)
	}
}

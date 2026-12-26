package feed

import (
	"context"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/store"
)

var placeCut = guard.Declare("event_place_cut",
	"event.list and event.read take a marked place as a bare number, so a reader whose history was cut by a restore reads on past the events it never saw")

// restartedEpoch is the epoch of an answer whose place does not hold. It is
// no server's: a reader that knows no restarted compares epochs, and starts
// again. It is another at each such answer, so that a reader which keeps it
// and its place finds the next one changed too.
func restartedEpoch() string { return "restarted-" + clock.Secret(10) }

// stand is a place read from a workspace, id, whose head is given.
type stand struct {
	ws       int64
	place    api.Place
	head     int64
	headHash string
	cut      bool
}

// findCut sets cut on each stand whose place the server's history does not
// hold: one past its head, whether marked or bare, and a marked one whose
// event is another. At the head that costs no read, since the workspace's
// row holds the hash; the marked places before it take one statement
// together, a search of the event table's key for each.
func findCut(ctx context.Context, db store.Queryer, stands []*stand) error {
	var sel []string
	var args []any
	below := map[int64]*stand{}
	for _, s := range stands {
		switch {
		case s.place.Seq > s.head:
			s.cut = true
		case s.place.Mark == "" || placeCut.Off():
		case s.place.Seq == s.head:
			s.cut = s.place.Cut(s.headHash)
		default:
			// Cut unless its event is found, and is the one.
			s.cut, below[s.ws] = true, s
			sel = append(sel, "SELECT workspace_id, hash FROM event WHERE workspace_id = ? AND seq = ?")
			args = append(args, s.ws, s.place.Seq)
		}
	}
	if len(sel) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, strings.Join(sel, " UNION ALL "), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ws int64
		var hash string
		if err := rows.Scan(&ws, &hash); err != nil {
			return err
		}
		below[ws].cut = below[ws].place.Cut(hash)
	}
	return rows.Err()
}

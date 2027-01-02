package entry

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"testing"

	"baton/internal/guard"
	"baton/internal/store"
)

// A page of a ticket's entries needs all of them, to say what closed,
// corrected or answered each and how many there are, and a ticket may have
// thousands (BAT-332). So the outlines of long tickets are kept in memory
// between reads, and a page reads from the database the rows it shows.
//
// What is kept is good while no event since names its ticket: every command
// that writes an entry, or moves one, records an event that names the
// entry's ticket, in the same commit; under test a read fails where one did
// not (named). It is asked at every read, in the read's own transaction. A
// database put back under a running server, such as by PostgreSQL's change to
// a copy that lost the last commits, has other events under the same numbers,
// so the event it is as of is known by its hash too.
// Who may read the ticket is not decided here.

var (
	guardKeptFresh = guard.Declare("entry_kept_fresh",
		"a long ticket's entries are read as they were kept, whatever was written or moved since")
	guardKeptRedacted = guard.Declare("entry_kept_redacted",
		"a long ticket's entries are read as they were kept after a redaction whose event does not name the ticket")
	guardKeptOlder = guard.Declare("entry_kept_older",
		"a read that began before an entry was written or moved sees it, or keeps the ticket's entries as they were before it")
	guardKeptHistory = guard.Declare("entry_kept_history",
		"a long ticket's entries are read as they were kept in a history that the database no longer has")
	guardKeptInRead = guard.Declare("entry_kept_in_read",
		"what a write's transaction reads of a ticket's entries is kept, also when it is rolled back")
	guardKeptWords = guard.Declare("entry_kept_words",
		"what is kept of a ticket's entries holds the words they were declined or withdrawn with, also once a redaction took them")
	guardKeptBound = guard.Declare("entry_kept_bound",
		"every long ticket read since the server started keeps its entries in memory")
)

const (
	// keepFrom is how many entries a ticket has before its outlines are
	// kept: reading fewer costs about what asking whether they hold does.
	keepFrom = 200
	// keptMax is how many outlines are kept in all, of about 300 bytes.
	keptMax = 50_000
	// keptEvents is how many of its workspace's events since may be looked
	// through for the ticket's, before reading the outlines anew is cheaper.
	keptEvents = 2_000
)

// keptKey is a ticket of a workspace.
type keptKey struct {
	ws     int64
	ticket string
}

// keptList is a ticket's outlines, newest first, as of event seq of its
// workspace, whose hash is hash. Neither it nor an outline in it is changed
// once it is kept: readers share them.
type keptList struct {
	seq  int64
	hash string
	list []*outline
	used int64 // the order of its last use
}

// keptLists are the outlines kept, max of them at most: those of the
// tickets read last.
type keptLists struct {
	max  int
	mu   sync.Mutex
	of   map[keptKey]*keptList
	n    int // the outlines in all
	uses int64
}

// kept are the process's: it serves one database.
var kept = &keptLists{max: keptMax}

// get is what is kept of ticket k, nil for none.
func (ks *keptLists) get(k keptKey) *keptList {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	l := ks.of[k]
	if l != nil {
		ks.uses++
		l.used = ks.uses
	}
	return l
}

// put keeps list as ticket k's outlines as of event seq, unless a newer one
// is kept, and lets go of the lists used longest ago that are over max.
func (ks *keptLists) put(k keptKey, seq int64, hash string, list []*outline) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	was := ks.of[k]
	if was != nil && was.seq > seq && !guardKeptOlder.Off() {
		return
	}
	if was != nil {
		ks.n -= len(was.list)
		delete(ks.of, k)
	}
	if len(list) > ks.max {
		return
	}
	for ks.n+len(list) > ks.max && !guardKeptBound.Off() {
		var oldest keptKey
		first := int64(-1)
		for o, l := range ks.of {
			if first < 0 || l.used < first {
				oldest, first = o, l.used
			}
		}
		ks.n -= len(ks.of[oldest].list)
		delete(ks.of, oldest)
	}
	if ks.of == nil {
		ks.of = map[keptKey]*keptList{}
	}
	ks.uses++
	ks.of[k] = &keptList{seq: seq, hash: hash, list: list, used: ks.uses}
	ks.n += len(list)
}

// outlines reads the outline of every entry of a ticket, newest first, and
// the workspace's last event, from what is kept when that holds.
func outlines(ctx context.Context, q store.Queryer, ws int64, ticketID string) (list []*outline, head int64, err error) {
	var hash string
	if err := q.QueryRowContext(ctx, "SELECT event_seq, head_hash FROM workspace WHERE id = ?", ws).Scan(&head, &hash); err != nil {
		return nil, 0, err
	}
	k := keptKey{ws, ticketID}
	keep := store.InRead(q) || guardKeptInRead.Off()
	if l := kept.get(k); keep && l != nil {
		holds, err := l.holds(ctx, q, k, head, hash)
		if err != nil {
			return nil, 0, err
		}
		if holds {
			if head > l.seq {
				kept.put(k, head, hash, l.list)
			}
			return l.list, head, nil
		}
	}
	if list, err = loadOutlines(ctx, q, ws, ticketID); err != nil {
		return nil, 0, err
	}
	if keep && testing.Testing() {
		if err := named(ctx, q, k, head, hash, list); err != nil {
			return nil, 0, err
		}
	}
	if keep && len(list) >= keepFrom {
		kept.put(k, head, hash, list)
	}
	return list, head, nil
}

// holds reports whether l is what a read at event head, whose hash is hash,
// sees of ticket k: the event l is as of is still there, no event since names
// the ticket, and none is a redaction, which names a few of the tickets it
// reached.
func (l *keptList) holds(ctx context.Context, q store.Queryer, k keptKey, head int64, hash string) (bool, error) {
	switch {
	case guardKeptFresh.Off():
		return true, nil
	case head == l.seq:
		return hash == l.hash || guardKeptHistory.Off(), nil
	case head < l.seq:
		return guardKeptOlder.Off(), nil // it has what this read does not see
	case head-l.seq > keptEvents:
		return false, nil
	}
	another, redaction := "hash <> ?", " OR type = 'redaction.applied'"
	if guardKeptHistory.Off() {
		another = "hash <> ? AND 1 = 0"
	}
	if guardKeptRedacted.Off() {
		redaction = ""
	}
	var changed int64
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM event WHERE workspace_id = ? AND seq >= ?
		AND (seq = ? AND `+another+` OR seq > ? AND (ticket_ids LIKE ?`+redaction+`))`, k.ws, l.seq, l.seq, l.hash, l.seq, `%"`+k.ticket+`"%`).Scan(&changed)
	return changed == 0, err
}

// lastSeen are the outlines that tests last read of each ticket, however few.
var lastSeen = &keptLists{max: keptMax}

// named fails a read under test that finds other entries in a ticket than the
// read before it did, where what is kept would hold: a command wrote an entry,
// or moved one, without an event that names its ticket (BAT-337). Long tickets
// are rare in tests, so it looks at every ticket.
func named(ctx context.Context, q store.Queryer, k keptKey, head int64, hash string, list []*outline) error {
	if l := lastSeen.get(k); l != nil {
		holds, err := l.holds(ctx, q, k, head, hash)
		if err != nil {
			return err
		}
		if holds && !slices.EqualFunc(l.list, list, func(a, b *outline) bool { return *a == *b }) {
			return fmt.Errorf("the entries of ticket %s changed after event %d, and no event since names it: what writes an entry records an event with its ticket in ticket_ids (internal/entry/kept.go)", k.ticket, l.seq)
		}
	}
	lastSeen.put(k, head, hash, list)
	return nil
}

// through is the part of list, a ticket's outlines, that was written at or
// before event asOf; 0: all of it.
func through(list []*outline, asOf int64) []*outline {
	if asOf <= 0 {
		return list
	}
	return list[sort.Search(len(list), func(i int) bool { return list[i].CreatedSeq <= asOf }):]
}

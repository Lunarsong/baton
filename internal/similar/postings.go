package similar

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"baton/internal/store"
)

// BM25F's constants (design section 3).
const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// postingsCap is the in-memory postings' cap per instance (plan section
// 3): past it, a workspace is scanned.
var postingsCap int64 = 64 << 20

// posting is one ticket's counts of a term, by field.
type posting struct {
	doc int32
	tf  [nFields]uint16
}

// doc is one ticket's profile in the postings.
type doc struct {
	id     string
	number int64
	lens   [nFields]int32
	terms  []string // distinct, for the counts dropped when it is replaced
	dead   bool
}

// wsIndex is one workspace's lexical postings, exact at mark: every
// profile row written at or below mark is applied.
type wsIndex struct {
	mu       sync.RWMutex
	mark     int64
	markHash string
	docs     []doc
	byTicket map[string]int32
	post     map[string][]posting
	df       map[string]int32
	lenSum   [nFields]int64
	live     int
	nPost    int64
	// used is the ranking that last used it, and size its bytes when last
	// kept: the cache weighs other workspaces' postings by them without
	// their locks, for eviction.
	used, size atomic.Int64
}

// cache holds the instance's postings by workspace and database: its key
// is the workspace's id and the hash of its first event, and each ranking
// checks the hash at the postings' mark, so another database's workspace
// of the same id, or a restored one, is never ranked with them.
type cache struct {
	mu    sync.Mutex
	byKey map[string]*wsIndex
	tick  int64
}

var postings = &cache{byKey: map[string]*wsIndex{}}

func newIndex() *wsIndex {
	return &wsIndex{byTicket: map[string]int32{}, post: map[string][]posting{}, df: map[string]int32{}}
}

// bytes estimates the postings' memory.
func (ix *wsIndex) bytes() int64 {
	return 16*ix.nPost + 80*int64(len(ix.post)) + 160*int64(len(ix.docs))
}

// put applies one profile row, replacing the ticket's earlier one.
func (ix *wsIndex) put(id string, number int64, terms string) {
	if i, ok := ix.byTicket[id]; ok {
		ix.drop(i)
	}
	fields := parseProfile(terms)
	d := doc{id: id, number: number}
	counts := map[string]*[nFields]uint16{}
	for f := range fields {
		d.lens[f] = int32(len(fields[f]))
		ix.lenSum[f] += int64(d.lens[f])
		for _, t := range fields[f] {
			c := counts[t]
			if c == nil {
				c = &[nFields]uint16{}
				counts[t] = c
				d.terms = append(d.terms, t)
			}
			if c[f] < math.MaxUint16 {
				c[f]++
			}
		}
	}
	i := int32(len(ix.docs))
	slices.Sort(d.terms)
	for _, t := range d.terms {
		ix.post[t] = append(ix.post[t], posting{doc: i, tf: *counts[t]})
		ix.df[t]++
		ix.nPost++
	}
	ix.docs = append(ix.docs, d)
	ix.byTicket[id] = i
	ix.live++
}

// drop marks a document dead and takes its counts out; its postings stay
// until the next compaction.
func (ix *wsIndex) drop(i int32) {
	d := &ix.docs[i]
	d.dead = true
	for f := range d.lens {
		ix.lenSum[f] -= int64(d.lens[f])
	}
	for _, t := range d.terms {
		if ix.df[t]--; ix.df[t] == 0 {
			delete(ix.df, t)
		}
	}
	delete(ix.byTicket, d.id)
	ix.live--
	if dead := len(ix.docs) - ix.live; dead > 1000 && dead > ix.live {
		ix.compact()
	}
}

// compact drops the dead documents' postings.
func (ix *wsIndex) compact() {
	old := ix.docs
	remap := make([]int32, len(old))
	ix.docs = ix.docs[:0:0]
	for i, d := range old {
		remap[i] = -1
		if !d.dead {
			remap[i] = int32(len(ix.docs))
			ix.byTicket[d.id] = remap[i]
			ix.docs = append(ix.docs, d)
		}
	}
	ix.nPost = 0
	for t, ps := range ix.post {
		kept := ps[:0]
		for _, p := range ps {
			if remap[p.doc] >= 0 {
				p.doc = remap[p.doc]
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			delete(ix.post, t)
			continue
		}
		ix.post[t] = kept
		ix.nPost += int64(len(kept))
	}
}

// load applies the workspace's profile rows written above from and at or
// below to, with each ticket's number, in ticket order.
func (ix *wsIndex) load(ctx context.Context, q store.Queryer, ws, from, to int64) error {
	rows, err := q.QueryContext(ctx, `SELECT p.ticket_id, t.number, p.terms FROM ticket_profile p
		JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.ticket_id
		WHERE p.workspace_id = ? AND p.updated_seq > ? AND p.updated_seq <= ? ORDER BY t.number`, ws, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, terms string
		var n int64
		if err := rows.Scan(&id, &n, &terms); err != nil {
			return err
		}
		ix.put(id, n, terms)
	}
	return rows.Err()
}

// heads reads, in q's snapshot, the workspace's head and the hashes of its
// first event and of the event at mark.
func heads(ctx context.Context, q store.Queryer, ws, mark int64) (head int64, headHash, genesis, markHash string, err error) {
	if head, headHash, err = store.StreamHead(ctx, q, ws); err != nil {
		return
	}
	rows, err := q.QueryContext(ctx, "SELECT seq, hash FROM event WHERE workspace_id = ? AND seq IN (1, ?)", ws, mark)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s int64
		var h string
		if err = rows.Scan(&s, &h); err != nil {
			return
		}
		if s == 1 {
			genesis = h
		}
		if s == mark {
			markHash = h
		}
	}
	err = rows.Err()
	return
}

// indexFor returns workspace ws's postings exact at head, the head of q's
// snapshot: the instance's, caught up from their mark, when they are
// within the cap; else postings built for this ranking alone (the scan).
// held says which.
func indexFor(ctx context.Context, q store.Queryer, ws int64) (ix *wsIndex, head int64, held bool, err error) {
	head, headHash, genesis, _, err := heads(ctx, q, ws, 0)
	if err != nil {
		return nil, 0, false, err
	}
	key := cacheKey(ws, genesis)
	postings.mu.Lock()
	ix = postings.byKey[key]
	postings.tick++
	tick := postings.tick
	postings.mu.Unlock()

	if ix != nil {
		ix.mu.Lock()
		ok := ix.mark <= head
		if ok && ix.mark > 0 {
			var markHash string
			if _, _, _, markHash, err = heads(ctx, q, ws, ix.mark); err != nil {
				ix.mu.Unlock()
				return nil, 0, false, err
			}
			ok = markHash == ix.markHash
		}
		if ok {
			if ix.mark < head && !guardIndexCatchup.Off() {
				if err := ix.load(ctx, q, ws, ix.mark, head); err != nil {
					ix.mu.Unlock()
					return nil, 0, false, err
				}
				ix.mark, ix.markHash = head, headHash
			}
			ix.used.Store(tick)
			// Caught up, it may have grown: the instance's cap holds again,
			// evicting the least recently used others; grown past the cap
			// alone, this ranking uses it, then it goes.
			kept := postings.keep(key, ix)
			ix.mu.Unlock()
			return ix, head, kept, nil
		}
		// Held postings ahead of this snapshot serve the newer readers; this
		// one ranks with its own. Behind it with another chain, they go.
		older := ix.mark > head
		ix.mu.Unlock()
		if !older {
			postings.forget(key)
		}
		ix = nil
		if older {
			fresh := newIndex()
			if err := fresh.load(ctx, q, ws, -1, head); err != nil {
				return nil, 0, false, err
			}
			fresh.mark = head
			return fresh, head, false, nil
		}
	}

	// Build afresh from every profile at or below head.
	ix = newIndex()
	if err := ix.load(ctx, q, ws, -1, head); err != nil {
		return nil, 0, false, err
	}
	ix.mark, ix.markHash = head, headHash
	ix.used.Store(tick)
	if postings.keep(key, ix) {
		return ix, head, true, nil
	}
	return ix, head, false, nil
}

// keep holds ix under key when the instance's postings stay within the
// cap, evicting the least recently used workspaces first; past it, ix
// serves its one ranking and the workspace is scanned. Its caller holds
// ix's lock, or ix is its own build; the others are weighed by their used
// and size, never their postings, which their own rankings may be
// writing.
func (c *cache) keep(key string, ix *wsIndex) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.byKey[key]; ok && old.used.Load() > ix.used.Load() {
		return false // a newer build is held
	}
	delete(c.byKey, key)
	need := ix.bytes()
	ix.size.Store(need)
	if guardIndexCap.Off() {
		c.byKey[key] = ix
		return true
	}
	if need > postingsCap {
		return false
	}
	total := need
	keys := make([]string, 0, len(c.byKey))
	for k, o := range c.byKey {
		keys = append(keys, k)
		total += o.size.Load()
	}
	slices.SortFunc(keys, func(a, b string) int { return int(c.byKey[a].used.Load() - c.byKey[b].used.Load()) })
	for _, k := range keys {
		if total <= postingsCap {
			break
		}
		total -= c.byKey[k].size.Load()
		delete(c.byKey, k)
	}
	c.byKey[key] = ix
	return true
}

func (c *cache) forget(key string) {
	c.mu.Lock()
	delete(c.byKey, key)
	c.mu.Unlock()
}

// get is the postings held under key, or nil.
func (c *cache) get(key string) *wsIndex {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byKey[key]
}

// cacheKey is the cache's key for workspace ws of the database whose
// first event in it has the hash genesis. Every lookup uses it.
func cacheKey(ws int64, genesis string) string {
	return fmt.Sprintf("%d %s", ws, genesis)
}

// postingsConsistent compares the held postings of workspace ws, caught
// up to q's head, with postings built afresh from its profiles.
func postingsConsistent(ctx context.Context, q store.Queryer, ws int64) (string, error) {
	ix, head, held, err := indexFor(ctx, q, ws)
	if err != nil || !held {
		return "", err
	}
	fresh := newIndex()
	if err := fresh.load(ctx, q, ws, -1, head); err != nil {
		return "", err
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if ix.live != fresh.live || ix.lenSum != fresh.lenSum || len(ix.df) != len(fresh.df) {
		return fmt.Sprintf("workspace %d's postings hold %d profiles, a rebuild %d", ws, ix.live, fresh.live), nil
	}
	for t, n := range fresh.df {
		if ix.df[t] != n {
			return fmt.Sprintf("workspace %d's postings count %q in %d profiles, a rebuild in %d", ws, t, ix.df[t], n), nil
		}
	}
	return "", nil
}

// figures are the collection's figures a score reads.
type figures struct {
	n   float64
	avg [nFields]float64
}

func (ix *wsIndex) figures() figures {
	s := figures{n: float64(ix.live)}
	for f := range s.avg {
		if ix.live > 0 {
			s.avg[f] = float64(ix.lenSum[f]) / float64(ix.live)
		}
	}
	return s
}

func (s figures) idf(df int32) float64 {
	return math.Log(1 + (s.n-float64(df)+0.5)/(float64(df)+0.5))
}

// weighted is BM25F's field-weighted, length-normalised term count.
func (s figures) weighted(tf [nFields]uint16, lens [nFields]int32) float64 {
	w := 0.0
	for f := range tf {
		if tf[f] == 0 {
			continue
		}
		avg := s.avg[f]
		if avg <= 0 {
			avg = 1
		}
		w += fieldWeight[f] * float64(tf[f]) / (1 - bm25B + bm25B*float64(lens[f])/avg)
	}
	return w
}

func termScore(idf, w float64) float64 { return idf * w / (bm25K1 + w) }

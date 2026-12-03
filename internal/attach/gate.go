package attach

import (
	"context"
	"fmt"
	"sync"
	"time"

	"baton/internal/guard"
	"baton/internal/store"
)

// guardGate is the gate between uploads and the jobs that delete bytes.
var guardGate = guard.Declare("blob_gate",
	"a job deletes a file's bytes while an upload of the same bytes is between promoting them and inserting its row")

// gate keeps a file's bytes from being deleted while an upload of them is
// in flight: uploads share it, from before they promote the bytes until
// their command has inserted its row; a job that deletes bytes holds it
// alone. An upload's share lapses after its lease, so a command that never
// reached its insert cannot hold it for ever.
type gate struct {
	mu     sync.Mutex
	cond   *sync.Cond
	shared map[string]int
	alone  map[string]bool
}

var bytesGate = newGate()

func newGate() *gate {
	g := &gate{shared: map[string]int{}, alone: map[string]bool{}}
	g.cond = sync.NewCond(&g.mu)
	return g
}

func gateKey(ws int64, sha string) string { return fmt.Sprintf("%d/%s", ws, sha) }

// share waits while a job holds key alone, then shares it for at most
// lease; leave ends the share, once.
func (g *gate) share(key string, lease time.Duration) (leave func()) {
	if guardGate.Off() {
		return func() {}
	}
	g.mu.Lock()
	for g.alone[key] {
		g.cond.Wait()
	}
	g.shared[key]++
	g.mu.Unlock()
	var once sync.Once
	end := func() {
		once.Do(func() {
			g.mu.Lock()
			if g.shared[key]--; g.shared[key] <= 0 {
				delete(g.shared, key)
			}
			g.mu.Unlock()
			g.cond.Broadcast()
		})
	}
	t := time.AfterFunc(lease, end)
	return func() {
		t.Stop()
		end()
	}
}

// hold waits until no upload shares key and no job holds it, then holds it
// alone until release; it gives up when ctx ends.
func (g *gate) hold(ctx context.Context, key string) (release func(), err error) {
	if guardGate.Off() {
		return func() {}, nil
	}
	stop := context.AfterFunc(ctx, g.cond.Broadcast)
	defer stop()
	g.mu.Lock()
	for g.shared[key] > 0 || g.alone[key] {
		if ctx.Err() != nil {
			g.mu.Unlock()
			return nil, ctx.Err()
		}
		g.cond.Wait()
	}
	g.alone[key] = true
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		delete(g.alone, key)
		g.mu.Unlock()
		g.cond.Broadcast()
	}, nil
}

// bookkeep runs fn in one short write transaction outside the write path,
// holding workspace ws's lock as a command does, so fn sees every command
// that committed before it and none commits beside it. Bookkeeping writes
// no event (appendix E2): jobs and their outcomes.
func bookkeep(ctx context.Context, st *store.Store, ws int64, fn func(ctx context.Context, tx *store.Tx) error) error {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return err
	}
	defer release()
	conn, err := st.W.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if ws > 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE workspace SET lock_count = lock_count + 1 WHERE id = ?", ws); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

package ratelimit

import (
	"sync"
	"time"
)

// PerKey is an allowance a period for each key, such as a client
// address's CLI build downloads an hour. As the Limiter's, it refills
// evenly across the period, so a key past it waits only for its next
// share. It holds at most max keys in memory: past that it drops the
// keys the period has refilled, then any one key.
type PerKey struct {
	limit  int
	period int64 // milliseconds
	max    int
	mu     sync.Mutex
	tats   map[string]int64
	swept  int64
}

// NewPerKey returns an allowance of limit a period for each key, holding
// at most max keys; a limit of zero or less limits nothing.
func NewPerKey(limit int, period time.Duration, max int) *PerKey {
	return &PerKey{limit: limit, period: period.Milliseconds(), max: max, tats: map[string]int64{}}
}

// Take counts one for key at now, in milliseconds, and returns 0; or,
// counting nothing, the milliseconds until key's next one.
func (p *PerKey) Take(key string, now int64) int64 {
	if p.limit <= 0 {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	tat := max(p.tats[key], now) + p.period/int64(p.limit)
	if over := tat - now - p.period; over > 0 {
		return over
	}
	if _, ok := p.tats[key]; !ok {
		p.sweep(now, len(p.tats) >= p.max)
		if len(p.tats) >= p.max {
			for k := range p.tats {
				delete(p.tats, k)
				break
			}
		}
	}
	p.tats[key] = tat
	return 0
}

// Len is how many keys it holds.
func (p *PerKey) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.tats)
}

// sweep drops the keys the period has refilled: once a minute, or now
// when full.
func (p *PerKey) sweep(now int64, full bool) {
	if !full && now-p.swept < minute {
		return
	}
	p.swept = now
	for k, tat := range p.tats {
		if tat <= now {
			delete(p.tats, k)
		}
	}
}

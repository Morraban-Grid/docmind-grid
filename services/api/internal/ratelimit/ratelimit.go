// Package ratelimit provides in-memory per-key limits. State is local to one API instance.
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// idleTTL is how long an unused key is kept. It exceeds the time a bucket needs to refill,
// so forgetting a key never grants extra requests.
const idleTTL = 10 * time.Minute

type entry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// Limiter is a token bucket per key.
type Limiter struct {
	mu        sync.Mutex
	entries   map[string]*entry
	every     rate.Limit
	burst     int
	now       func() time.Time
	lastSweep time.Time
}

// NewLimiter allows perMinute requests per key, which may all arrive in one burst.
func NewLimiter(perMinute int) *Limiter {
	return &Limiter{
		entries: map[string]*entry{},
		every:   rate.Limit(float64(perMinute) / 60),
		burst:   perMinute,
		now:     time.Now,
	}
}

// SetClock replaces the time source (used in tests).
func (l *Limiter) SetClock(now func() time.Time) { l.now = now }

// Len returns the number of keys currently tracked.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// Allow consumes one token for key. When refused it returns how long to wait.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	e, ok := l.entries[key]
	if !ok {
		e = &entry{limiter: rate.NewLimiter(l.every, l.burst)}
		l.entries[key] = e
	}
	e.lastSeen = now

	r := e.limiter.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now) // refused requests must not push the wait further away
		return false, delay
	}
	return true, 0
}

func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < idleTTL {
		return
	}
	l.lastSweep = now
	for k, e := range l.entries {
		if now.Sub(e.lastSeen) >= idleTTL {
			delete(l.entries, k)
		}
	}
}

// Gate caps how many operations a key may run at the same time.
type Gate struct {
	mu     sync.Mutex
	active map[string]int
	max    int
}

// NewGate allows at most max concurrent operations per key.
func NewGate(max int) *Gate { return &Gate{active: map[string]int{}, max: max} }

// Acquire takes a slot. The returned release function must be called when ok is true.
func (g *Gate) Acquire(key string) (release func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active[key] >= g.max {
		return nil, false
	}
	g.active[key]++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.active[key]--; g.active[key] == 0 {
			delete(g.active, key)
		}
	}, true
}

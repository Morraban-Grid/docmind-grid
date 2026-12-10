package ratelimit_test

import (
	"testing"
	"time"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/ratelimit"
)

func TestLimiterBurstRefillAndIsolation(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := ratelimit.NewLimiter(3)
	l.SetClock(func() time.Time { return now })

	for i := range 3 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	ok, wait := l.Allow("a")
	if ok || wait <= 0 || wait > 20*time.Second {
		t.Fatalf("4th request: ok=%v wait=%v", ok, wait)
	}
	for range 50 {
		l.Allow("a") // hammering while refused must not extend the wait
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("another key was affected")
	}
	now = now.Add(wait)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("not allowed after the advertised wait")
	}
}

func TestLimiterForgetsIdleKeys(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := ratelimit.NewLimiter(1)
	l.SetClock(func() time.Time { return now })
	l.Allow("a")
	l.Allow("b")
	now = now.Add(time.Hour)
	l.Allow("c")
	if l.Len() != 1 {
		t.Fatalf("tracked keys = %d, want 1", l.Len())
	}
}

func TestGate(t *testing.T) {
	g := ratelimit.NewGate(2)
	r1, ok1 := g.Acquire("u")
	_, ok2 := g.Acquire("u")
	if _, ok3 := g.Acquire("u"); !ok1 || !ok2 || ok3 {
		t.Fatalf("got %v %v %v", ok1, ok2, ok3)
	}
	if _, ok := g.Acquire("other"); !ok {
		t.Fatal("another key was affected")
	}
	r1()
	if _, ok := g.Acquire("u"); !ok {
		t.Fatal("slot not released")
	}
}

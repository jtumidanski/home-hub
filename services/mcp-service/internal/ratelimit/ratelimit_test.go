package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

var _ Limiter = (*SlidingWindow)(nil)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func allow(t *testing.T, s *SlidingWindow, key uuid.UUID, at time.Time, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		if ok, retry := s.Allow(key, at); !ok || retry != 0 {
			t.Fatalf("call %d of %d: ok=%v retry=%v", i, n, ok, retry)
		}
	}
}

func refuse(t *testing.T, s *SlidingWindow, key uuid.UUID, at time.Time, want time.Duration) {
	t.Helper()
	ok, retry := s.Allow(key, at)
	if ok || retry != want {
		t.Fatalf("ok=%v retry=%v, want refused with %v", ok, retry, want)
	}
}

func TestLimitAndRetryAfter(t *testing.T) {
	s, key := NewSlidingWindow(120, time.Minute), uuid.New()

	allow(t, s, key, t0, 120)
	refuse(t, s, key, t0.Add(10*time.Second), 50*time.Second)
	allow(t, s, key, t0.Add(time.Minute), 1)
}

func TestNoBurstAtWindowBoundary(t *testing.T) {
	s, key := NewSlidingWindow(120, time.Minute), uuid.New()

	allow(t, s, key, t0.Add(59*time.Second), 120)
	for range 120 {
		refuse(t, s, key, t0.Add(61*time.Second), 58*time.Second)
	}
}

func TestKeysAreIndependent(t *testing.T) {
	s, a, b := NewSlidingWindow(2, time.Minute), uuid.New(), uuid.New()

	allow(t, s, a, t0, 2)
	refuse(t, s, a, t0, time.Minute)
	allow(t, s, b, t0, 2)
}

func TestRefusedCallsAreNotRecorded(t *testing.T) {
	s, key := NewSlidingWindow(2, time.Minute), uuid.New()

	allow(t, s, key, t0, 2)
	for i := range 50 {
		at := time.Duration(i+1) * time.Second
		refuse(t, s, key, t0.Add(at), time.Minute-at)
	}
	allow(t, s, key, t0.Add(time.Minute), 2)
}

func TestIdleKeysAreEvicted(t *testing.T) {
	s := NewSlidingWindow(2, time.Minute)
	for range 10 {
		allow(t, s, uuid.New(), t0, 1)
	}
	active := uuid.New()
	allow(t, s, active, t0.Add(30*time.Second), 1)

	allow(t, s, active, t0.Add(61*time.Second), 1)

	if len(s.calls) != 1 {
		t.Fatalf("tracked keys = %d, want only the active one", len(s.calls))
	}
	refuse(t, s, active, t0.Add(61*time.Second), 29*time.Second)
}

func TestConcurrentCallsRespectTheLimit(t *testing.T) {
	s := NewSlidingWindow(120, time.Minute)
	keys := []uuid.UUID{uuid.New(), uuid.New()}
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if ok, _ := s.Allow(keys[i%len(keys)], t0); ok {
					allowed.Add(1)
				}
			}
		}()
	}
	wg.Wait()

	if got := allowed.Load(); got != 240 {
		t.Fatalf("allowed = %d, want 240", got)
	}
}

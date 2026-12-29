// Package ratelimit limits how many calls each API key may make.
package ratelimit

import (
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Limiter decides whether key may make a call at now. A refusal says how long
// to wait.
type Limiter interface {
	Allow(key uuid.UUID, now time.Time) (ok bool, retryAfter time.Duration)
}

// SlidingWindow allows each key limit calls in any window. It remembers the
// times of the calls it allowed, so there is no burst at a window boundary.
type SlidingWindow struct {
	limit  int
	window time.Duration

	mu        sync.Mutex
	calls     map[uuid.UUID][]time.Time // oldest first, never empty
	lastSweep time.Time
}

// NewSlidingWindow returns a limiter allowing limit calls per key per window.
// limit must be at least 1.
func NewSlidingWindow(limit int, window time.Duration) *SlidingWindow {
	return &SlidingWindow{
		limit:  limit,
		window: window,
		calls:  make(map[uuid.UUID][]time.Time),
	}
}

// Allow implements Limiter. Refused calls are not recorded.
func (s *SlidingWindow) Allow(key uuid.UUID, now time.Time) (bool, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(now)

	times := s.calls[key]
	expired := 0
	for expired < len(times) && now.Sub(times[expired]) >= s.window {
		expired++
	}
	times = slices.Delete(times, 0, expired)

	if len(times) >= s.limit {
		s.calls[key] = times
		return false, times[0].Add(s.window).Sub(now)
	}
	s.calls[key] = append(times, now)
	return true, 0
}

// sweep drops keys with no call inside the window. It runs at most once per
// window, so the cost is spread across calls and no goroutine is needed.
func (s *SlidingWindow) sweep(now time.Time) {
	if now.Sub(s.lastSweep) < s.window {
		return
	}
	s.lastSweep = now
	for key, times := range s.calls {
		if now.Sub(times[len(times)-1]) >= s.window {
			delete(s.calls, key)
		}
	}
}

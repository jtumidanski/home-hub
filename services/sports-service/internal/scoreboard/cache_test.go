package scoreboard

import (
	"testing"
	"time"
)

func wk(i int) cacheKey { return weekKey(WeekRef{2026, 2, i}) }

func fill(c *cache, n int) {
	for i := 1; i <= n; i++ {
		c.put(wk(i), entry{})
	}
}

func TestCache(t *testing.T) {
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

	t.Run("evicts oldest at capacity", func(t *testing.T) {
		c := newCache(CacheCapacity)
		fill(c, 65)
		if _, ok := c.peek(wk(1)); ok {
			t.Error("first key should be evicted")
		}
		if _, ok := c.peek(wk(65)); !ok {
			t.Error("65th key should be present")
		}
	})
	t.Run("get bumps recency", func(t *testing.T) {
		c := newCache(CacheCapacity)
		fill(c, 64)
		c.get(wk(1), now)
		c.put(wk(65), entry{})
		if _, ok := c.peek(wk(1)); !ok {
			t.Error("k1 should be retained")
		}
		if _, ok := c.peek(wk(2)); ok {
			t.Error("k2 should be evicted")
		}
	})
	t.Run("expired retained", func(t *testing.T) {
		c := newCache(CacheCapacity)
		c.put(wk(1), entry{expiresAt: now.Add(-time.Second)})
		_, fresh, ok := c.get(wk(1), now)
		if !ok || fresh {
			t.Errorf("ok=%v fresh=%v, want ok=true fresh=false", ok, fresh)
		}
	})
	t.Run("fresh entry", func(t *testing.T) {
		c := newCache(CacheCapacity)
		c.put(wk(1), entry{expiresAt: now.Add(time.Second)})
		if _, fresh, ok := c.get(wk(1), now); !ok || !fresh {
			t.Errorf("ok=%v fresh=%v, want both true", ok, fresh)
		}
	})
	t.Run("peek does not bump", func(t *testing.T) {
		c := newCache(CacheCapacity)
		fill(c, 64)
		c.peek(wk(1))
		c.put(wk(65), entry{})
		if _, ok := c.peek(wk(1)); ok {
			t.Error("k1 should be evicted")
		}
	})
	t.Run("key strings", func(t *testing.T) {
		if got := currentKey().String(); got != "current" {
			t.Errorf("got %q", got)
		}
		if got := weekKey(WeekRef{2026, 2, 13}).String(); got != "2026-2-13" {
			t.Errorf("got %q", got)
		}
	})
}

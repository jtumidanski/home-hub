package scoreboard

import (
	"container/list"
	"sync"
	"time"
)

type cacheKey struct {
	current bool
	ref     WeekRef
}

func (k cacheKey) String() string {
	if k.current {
		return "current"
	}
	return k.ref.String()
}

func currentKey() cacheKey       { return cacheKey{current: true} }
func weekKey(r WeekRef) cacheKey { return cacheKey{ref: r} }

type entry struct {
	sb        Scoreboard
	notFound  bool
	fetchedAt time.Time
	expiresAt time.Time
}

type item struct {
	key cacheKey
	e   entry
}

// cache is a fixed-capacity LRU. Expired entries are retained (for stale serving)
// until evicted by capacity.
type cache struct {
	mu       sync.Mutex
	capacity int
	ll       *list.List
	items    map[cacheKey]*list.Element
}

func newCache(capacity int) *cache {
	return &cache{capacity: capacity, ll: list.New(), items: make(map[cacheKey]*list.Element)}
}

// get returns the entry and whether it is fresh at now; it bumps recency.
func (c *cache) get(k cacheKey, now time.Time) (entry, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[k]
	if !ok {
		return entry{}, false, false
	}
	c.ll.MoveToFront(el)
	e := el.Value.(*item).e
	return e, now.Before(e.expiresAt), true
}

// peek returns the entry without affecting recency.
func (c *cache) peek(k cacheKey) (entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[k]
	if !ok {
		return entry{}, false
	}
	return el.Value.(*item).e, true
}

func (c *cache) put(k cacheKey, e entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		el.Value.(*item).e = e
		c.ll.MoveToFront(el)
		return
	}
	c.items[k] = c.ll.PushFront(&item{key: k, e: e})
	for c.ll.Len() > c.capacity {
		last := c.ll.Back()
		c.ll.Remove(last)
		delete(c.items, last.Value.(*item).key)
	}
}

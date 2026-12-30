// Package lru is an in-process LRU cache: a fixed number of entries, an optional ttl per entry, one mutex.
package lru

import (
	"container/list"
	"errors"
	"sync"
	"time"
)

// errMaxEntries is New with a cap that cannot hold an entry.
var errMaxEntries = errors.New("lru: maxEntries must be positive")

// entry is one stored value, held by its element of the recency list.
type entry struct {
	// key is the entries map key, so an entry taken from the list can be deleted from the map.
	key   string
	value any
	// expireAt is when the entry stops being returned; the zero time means never.
	expireAt time.Time
}

// Cache holds at most maxEntries values and evicts the least recently used one to store a new key. Safe for concurrent use.
// It starts no goroutine and needs no Close: an expired entry is dropped when it is read or when it reaches the cold end.
type Cache struct {
	maxEntries int
	now        func() time.Time

	mu      sync.Mutex
	entries map[string]*list.Element
	// recency holds the *entry values from the most recently used (front) to the least (back).
	recency *list.List
}

// New builds a cache of at most maxEntries entries. The cap counts entries, not bytes. Zero or less fails.
func New(maxEntries int) (*Cache, error) {
	if maxEntries <= 0 {
		return nil, errMaxEntries
	}
	return &Cache{
		maxEntries: maxEntries,
		now:        time.Now,
		entries:    map[string]*list.Element{},
		recency:    list.New(),
	}, nil
}

// SetNowForTest replaces the clock. Production callers must not use this.
func (c *Cache) SetNowForTest(now func() time.Time) {
	if now == nil {
		c.now = time.Now
		return
	}
	c.now = now
}

// Get returns the value stored for key and makes it the most recently used. found is false when key is missing or expired.
func (c *Cache) Get(key string) (value any, found bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	stored := element.Value.(*entry)
	if !stored.expireAt.IsZero() && !c.now().Before(stored.expireAt) {
		c.removeLocked(element)
		return nil, false
	}
	c.recency.MoveToFront(element)
	return stored.value, true
}

// Set stores value for key, replacing the previous value and ttl, and makes it the most recently used. A new key in a full
// cache evicts the least recently used entry. ttl 0 means the entry does not expire. A negative ttl is already expired: the
// key is removed and nothing is stored.
func (c *Cache) Set(key string, value any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if ttl < 0 {
		if ok {
			c.removeLocked(element)
		}
		return
	}
	var expireAt time.Time
	if ttl > 0 {
		expireAt = c.now().Add(ttl)
	}
	if ok {
		stored := element.Value.(*entry)
		stored.value = value
		stored.expireAt = expireAt
		c.recency.MoveToFront(element)
		return
	}
	if len(c.entries) >= c.maxEntries {
		c.removeLocked(c.recency.Back())
	}
	c.entries[key] = c.recency.PushFront(&entry{key: key, value: value, expireAt: expireAt})
}

// Delete removes key. A missing key is a no-op.
func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.entries[key]; ok {
		c.removeLocked(element)
	}
}

// Purge removes every entry.
func (c *Cache) Purge() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]*list.Element{}
	c.recency.Init()
}

// Len is how many entries are stored, including expired ones not dropped yet.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// removeLocked deletes a stored entry from the map and the recency list. Caller holds c.mu.
func (c *Cache) removeLocked(element *list.Element) {
	c.recency.Remove(element)
	delete(c.entries, element.Value.(*entry).key)
}

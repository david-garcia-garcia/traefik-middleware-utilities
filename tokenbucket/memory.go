package tokenbucket

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// memEntry is one in-memory source bucket and its lazy expire time, held by its element of Memory's expiry list.
type memEntry struct {
	tokens   float64
	last     int64
	expireAt time.Time
	// key is the buckets map key, so an entry taken from the list can be deleted from the map.
	key string
}

// Memory is an in-process Traefik token bucket (Lua formulas, not x/time/rate).
// Each value is its own key space: Allow on one *Memory does not consume tokens stored on another.
// To share a budget across routers or reloads, share one *Memory (for example a reclaim table keyed by middleware name).
type Memory struct {
	clock clockConfig
	now   func() time.Time

	mu      sync.Mutex
	buckets map[string]*list.Element
	// expiry holds the *memEntry values. Every Allow sets expireAt = now + ttl (ttl is fixed) and moves its entry to the
	// back, so the front expires first while the clock does not move backwards.
	expiry *list.List
}

// maxMemorySources is Traefik's in-memory source cap (ttlmap maxSources).
const maxMemorySources = 65536

// NewMemory builds an in-process limiter. rate is requests per second.
// ttl is a minimum idle lifetime. The library raises it to the whole seconds needed to refill burst at rate, including maxDelay, so an expired bucket is already full and recreating it grants nothing (traefik/traefik#13957).
// The returned value has its own bucket map. To share a budget across routers or reloads, reuse this *Memory (for example via reclaim keyed by middleware name).
func NewMemory(rate float64, burst int64, maxDelay, ttl time.Duration) (*Memory, error) {
	if err := validateClock(rate, burst, maxDelay, ttl); err != nil {
		return nil, err
	}
	ttl = effectiveTTL(rate, burst, maxDelay, ttl)
	return &Memory{
		clock: clockConfig{
			rate:     rate,
			burst:    burst,
			maxDelay: maxDelay,
			ttl:      ttl,
			period:   refillPeriod(rate, burst),
		},
		now:     time.Now,
		buckets: map[string]*list.Element{},
		expiry:  list.New(),
	}, nil
}

// SetNowForTest replaces the clock. Production callers must not use this.
func (m *Memory) SetNowForTest(now func() time.Time) {
	if now == nil {
		m.now = time.Now
		return
	}
	m.now = now
}

// Allow consumes one token for key and returns its Status: whether it is allowed, the wait as Delay or RetryAfter, and the
// bucket after this consume. The Status is the zero value when the error is non-nil. A ctx already done returns its error
// and charges nothing. HTTP mapping (499 on Canceled, no wait when wait==0) belongs to the middleware (see
// traefik/traefik#14173).
func (m *Memory) Allow(ctx context.Context, key string) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	nowMicro := now.UnixMicro()
	// Idle longer than ttl is a new bucket (Traefik TTL map).
	var entry *memEntry
	if element, ok := m.buckets[key]; ok {
		entry = element.Value.(*memEntry)
		if now.Before(entry.expireAt) {
			// Its expireAt is about to become the latest, so it moves to the back.
			m.expiry.MoveToBack(element)
		} else {
			m.removeLocked(element)
			entry = nil
		}
	}
	if entry == nil {
		// Drop expired sources (and one live source at the cap) so the map cannot grow without bound.
		m.makeRoomLocked(now)
		// Missing or TTL-expired key is a full bucket, then consumeOne.
		entry = &memEntry{tokens: float64(m.clock.burst), last: nowMicro, key: key}
		m.buckets[key] = m.expiry.PushBack(entry)
	}
	tokens, last, waitMicro := consumeOne(entry.tokens, entry.last, m.clock.limitPerMicro(), float64(m.clock.burst), nowMicro, m.clock.maxDelay.Microseconds())
	entry.tokens = tokens
	entry.last = last
	entry.expireAt = now.Add(m.clock.ttl)
	return newStatus(m.clock, tokens, waitMicro), nil
}

// makeRoomLocked removes expired sources from the front of the expiry list, then the front itself when the store is
// still at maxMemorySources, so a new source can be stored. Caller holds m.mu.
func (m *Memory) makeRoomLocked(now time.Time) {
	for front := m.expiry.Front(); front != nil && !now.Before(front.Value.(*memEntry).expireAt); front = m.expiry.Front() {
		m.removeLocked(front)
	}
	if len(m.buckets) >= maxMemorySources {
		m.removeLocked(m.expiry.Front())
	}
}

// removeLocked deletes a stored source from the map and the expiry list. Caller holds m.mu.
func (m *Memory) removeLocked(element *list.Element) {
	m.expiry.Remove(element)
	delete(m.buckets, element.Value.(*memEntry).key)
}

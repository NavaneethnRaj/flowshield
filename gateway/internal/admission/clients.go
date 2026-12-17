package admission

import (
	"container/list"
	"hash/maphash"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const clientShards = 64

// ClientLimiter is a per-client token bucket table with bounded memory:
// at most maxClients entries (split over shards), least-recently-used
// eviction when full, and expiry of entries idle for longer than ttl.
// Keys are hashed with a per-process random seed; raw client identifiers are
// never stored. An evicted client restarts with a full bucket (documented
// trade-off of bounded state).
type ClientLimiter struct {
	name     string
	rate     float64
	burst    float64
	ttl      time.Duration
	perShard int
	seed     maphash.Seed
	now      func() time.Time
	shards   [clientShards]clientShard

	evictions atomic.Int64
	expired   atomic.Int64
}

type clientShard struct {
	mu  sync.Mutex
	m   map[uint64]*list.Element
	lru list.List // front = most recently used
}

type clientEntry struct {
	key    uint64
	tokens float64
	last   time.Time
}

// NewClientLimiter returns nil when rate <= 0 (no per-client limit).
func NewClientLimiter(name string, rate float64, burst, maxClients int, ttl time.Duration, now func() time.Time) *ClientLimiter {
	if rate <= 0 {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	per := (maxClients + clientShards - 1) / clientShards
	if per < 1 {
		per = 1
	}
	c := &ClientLimiter{name: name, rate: rate, burst: float64(burst), ttl: ttl, perShard: per,
		seed: maphash.MakeSeed(), now: now}
	for i := range c.shards {
		c.shards[i].m = make(map[uint64]*list.Element)
	}
	return c
}

func (c *ClientLimiter) Name() string { return c.name }

// Allow takes one token from the client's bucket.
func (c *ClientLimiter) Allow(client string) (bool, time.Duration) {
	if c == nil {
		return true, 0
	}
	h := maphash.String(c.seed, client)
	s := &c.shards[h%clientShards]
	now := c.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var e *clientEntry
	if el, ok := s.m[h]; ok {
		e = el.Value.(*clientEntry)
		if now.Sub(e.last) > c.ttl { // idle past ttl: same as a fresh entry
			e.tokens = c.burst
		} else if elapsed := now.Sub(e.last).Seconds(); elapsed > 0 {
			e.tokens = math.Min(c.burst, e.tokens+elapsed*c.rate)
		}
		e.last = now
		s.lru.MoveToFront(el)
	} else {
		if s.lru.Len() >= c.perShard {
			old := s.lru.Back()
			s.lru.Remove(old)
			delete(s.m, old.Value.(*clientEntry).key)
			c.evictions.Add(1)
		}
		e = &clientEntry{key: h, tokens: c.burst, last: now}
		s.m[h] = s.lru.PushFront(e)
	}
	if e.tokens >= 1 {
		e.tokens--
		return true, 0
	}
	return false, time.Duration((1 - e.tokens) / c.rate * float64(time.Second))
}

// Sweep removes entries idle for longer than ttl. LRU order means it stops
// at the first live entry of each shard, so the cost is O(expired).
func (c *ClientLimiter) Sweep() {
	if c == nil {
		return
	}
	now := c.now()
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		for el := s.lru.Back(); el != nil; el = s.lru.Back() {
			e := el.Value.(*clientEntry)
			if now.Sub(e.last) <= c.ttl {
				break
			}
			s.lru.Remove(el)
			delete(s.m, e.key)
			c.expired.Add(1)
		}
		s.mu.Unlock()
	}
}

// Len returns the number of tracked clients.
func (c *ClientLimiter) Len() int {
	if c == nil {
		return 0
	}
	n := 0
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		n += s.lru.Len()
		s.mu.Unlock()
	}
	return n
}

// Capacity returns the maximum number of tracked clients.
func (c *ClientLimiter) Capacity() int {
	if c == nil {
		return 0
	}
	return c.perShard * clientShards
}

// Evictions and Expired count entries dropped because the table was full or idle.
func (c *ClientLimiter) Evictions() int64 { return c.evictions.Load() }
func (c *ClientLimiter) Expired() int64   { return c.expired.Load() }

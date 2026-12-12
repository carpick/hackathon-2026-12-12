package twelvedata

import (
	"sync"
	"time"
)

const (
	// memoryTTL matches the persistent market_cache expiry.
	memoryTTL = 24 * time.Hour
	// ephemeralTTL covers one news polling bucket (one UTC minute) plus slack.
	ephemeralTTL = 2 * time.Minute
	// sweepEvery bounds how many inserts may happen between expiry sweeps.
	sweepEvery = 256
)

type memEntry struct {
	payload []byte
	expires time.Time
}

// memCache is an in-process response cache with per-entry expiry. Expired entries
// are dropped on read and swept periodically on insert, so per-minute news keys
// cannot accumulate without bound.
type memCache struct {
	mu      sync.Mutex
	entries map[string]memEntry
	inserts int
}

func newMemCache() *memCache {
	return &memCache{entries: make(map[string]memEntry)}
}

func (m *memCache) Load(key string, now time.Time) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		return nil, false
	}
	if !now.Before(e.expires) {
		delete(m.entries, key)
		return nil, false
	}
	return e.payload, true
}

func (m *memCache) Store(key string, payload []byte, expires time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = memEntry{payload: payload, expires: expires}
	m.inserts++
	if m.inserts%sweepEvery == 0 {
		m.sweepLocked(time.Now())
	}
}

func (m *memCache) sweepLocked(now time.Time) {
	for k, e := range m.entries {
		if !now.Before(e.expires) {
			delete(m.entries, k)
		}
	}
}

// Len reports the number of cached entries (tests).
func (m *memCache) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

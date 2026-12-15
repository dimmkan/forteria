package auth

import (
	"sync"
	"time"
)

type LoginThrottle struct {
	mu      sync.Mutex
	entries map[string]throttleEntry
	now     func() time.Time
}

type throttleEntry struct {
	failures int
	window   time.Time
	blocked  time.Time
}

func NewLoginThrottle() *LoginThrottle {
	return &LoginThrottle{entries: map[string]throttleEntry{}, now: time.Now}
}

func (t *LoginThrottle) Allow(key string) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	entry := t.entries[key]
	if now.After(entry.blocked) {
		entry.blocked = time.Time{}
	}
	if now.Sub(entry.window) >= 5*time.Minute {
		entry.failures = 0
		entry.window = now
	}
	t.entries[key] = entry
	if entry.blocked.After(now) {
		return entry.blocked.Sub(now), false
	}
	return 0, true
}

func (t *LoginThrottle) Fail(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	entry := t.entries[key]
	if now.Sub(entry.window) >= 5*time.Minute {
		entry.failures = 0
		entry.window = now
	}
	entry.failures++
	if entry.failures >= 5 {
		entry.blocked = now.Add(time.Minute)
		entry.failures = 0
	}
	t.entries[key] = entry
}

func (t *LoginThrottle) Reset(key string) {
	t.mu.Lock()
	delete(t.entries, key)
	t.mu.Unlock()
}

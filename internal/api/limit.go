package api

import (
	"sync"
	"time"
)

// limits counts events per key in fixed windows, in memory: a restart forgets
// them, which is fine for slowing down password guessing. When it holds too
// many keys, expired ones are dropped, and if that isn't enough, all of them,
// so a flood of distinct keys can't grow it without bound.
type limits struct {
	mu   sync.Mutex
	keys map[string]*window
}

type window struct {
	count int
	until time.Time
}

const maxLimitKeys = 50_000

func (l *limits) over(key string, max int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.keys[key]
	return w != nil && now.Before(w.until) && w.count >= max
}

func (l *limits) add(key string, d time.Duration, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys == nil {
		l.keys = map[string]*window{}
	}
	w := l.keys[key]
	if w == nil || !now.Before(w.until) {
		if len(l.keys) >= maxLimitKeys {
			l.prune(now)
		}
		w = &window{until: now.Add(d)}
		l.keys[key] = w
	}
	w.count++
}

func (l *limits) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.keys, key)
}

func (l *limits) prune(now time.Time) {
	for k, w := range l.keys {
		if !now.Before(w.until) {
			delete(l.keys, k)
		}
	}
	if len(l.keys) >= maxLimitKeys {
		clear(l.keys)
	}
}

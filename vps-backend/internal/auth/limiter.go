package auth

import (
	"sync"
	"time"
)

// Limiter menghitung kegagalan per kunci dalam jendela waktu bergeser.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu   sync.Mutex
	hits map[string][]time.Time
}

func NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{max: max, window: window, now: now, hits: map[string][]time.Time{}}
}

func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune()
	return len(l.hits[key]) >= l.max
}

func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune()
	l.hits[key] = append(l.hits[key], l.now())
}

func (l *Limiter) prune() {
	cutoff := l.now().Add(-l.window)
	for k, times := range l.hits {
		i := 0
		for i < len(times) && !times[i].After(cutoff) {
			i++
		}
		if i == len(times) {
			delete(l.hits, k)
		} else {
			l.hits[k] = times[i:]
		}
	}
}

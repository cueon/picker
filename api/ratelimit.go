package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Limiter allows each client a number of requests per minute. It protects the
// routes that can cost a call to the ranking source, so that no single visitor
// can use up the quota the weekly collection needs.
type Limiter struct {
	perMinute int
	now       func() time.Time

	mu      sync.Mutex
	windows map[string]*window
}

type window struct {
	start time.Time
	count int
}

const maxClients = 10000

func NewLimiter(perMinute int, now func() time.Time) *Limiter {
	return &Limiter{perMinute: perMinute, now: now, windows: map[string]*window{}}
}

// Allow counts one request from the client and reports whether it is within the limit.
func (l *Limiter) Allow(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	w := l.windows[client]
	if w == nil || t.Sub(w.start) >= time.Minute {
		if len(l.windows) >= maxClients {
			l.forgetOld(t)
		}
		w = &window{start: t}
		l.windows[client] = w
	}
	w.count++
	return w.count <= l.perMinute
}

// forgetOld drops clients whose minute is over, so the table cannot grow without bound.
func (l *Limiter) forgetOld(t time.Time) {
	for k, w := range l.windows {
		if t.Sub(w.start) >= time.Minute {
			delete(l.windows, k)
		}
	}
}

// clientOf names the caller. Behind a proxy the address that connects is the
// proxy's, so the last X-Forwarded-For entry (the one the proxy itself added)
// is used; an earlier one could be made up by the caller.
func clientOf(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limited wraps a handler with the limiter; a nil limiter lets everything through.
func (l *Limiter) limited(next http.HandlerFunc) http.HandlerFunc {
	if l == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(clientOf(r)) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "요청이 너무 많아요. 잠시 뒤에 다시 시도해 주세요.")
			return
		}
		next(w, r)
	}
}

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterAllowsPerMinuteAndPerClient(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	l := NewLimiter(2, func() time.Time { return now })

	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("two requests are within the limit")
	}
	if l.Allow("a") {
		t.Fatal("the third request in the minute must be refused")
	}
	if !l.Allow("b") {
		t.Fatal("another client has its own allowance")
	}
	now = now.Add(61 * time.Second)
	if !l.Allow("a") {
		t.Fatal("the allowance returns after the minute")
	}
}

func TestLimiterForgetsOldClients(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	l := NewLimiter(1, func() time.Time { return now })
	for i := 0; i < maxClients; i++ {
		l.Allow(string(rune(0x4e00+i%5000)) + string(rune(i/5000+0x30)))
	}
	now = now.Add(2 * time.Minute)
	l.Allow("fresh")
	if n := len(l.windows); n > 10 {
		t.Fatalf("%d clients kept after their minute was over", n)
	}
}

func TestClientOfUsesTheLastForwardedAddress(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	if got := clientOf(r); got != "10.0.0.1" {
		t.Fatalf("direct = %q", got)
	}
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if got := clientOf(r); got != "203.0.113.9" {
		t.Fatalf("forwarded = %q, a made-up first entry must not be trusted", got)
	}
}

func TestLimitedAnswers429WithRetryAfter(t *testing.T) {
	l := NewLimiter(1, time.Now)
	h := l.limited(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	do := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "1.2.3.4:1"
		h(rec, req)
		return rec
	}
	if do().Code != 200 {
		t.Fatal("the first request passes")
	}
	rec := do()
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("status=%d retry-after=%q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestNilLimiterLetsEverythingThrough(t *testing.T) {
	var l *Limiter
	called := false
	l.limited(func(http.ResponseWriter, *http.Request) { called = true })(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !called {
		t.Fatal("a nil limiter must not block")
	}
}

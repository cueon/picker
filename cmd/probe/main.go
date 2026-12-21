// Command probe checks a GenRank API key and prints what the API returns, so
// the response shape and the key's allowance can be confirmed before the first
// collection. The ranking body is saved to probe-out/ (git-ignored).
//
//	GENRANK_API_KEY=... go run ./cmd/probe [category-key]
//
// It makes two calls, so it is cheap against the daily quota.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"picklist/infrastructure/genrank"
)

// lastHeaders remembers the headers of the latest response, so the allowance
// can be read without spending a call on it.
type lastHeaders struct {
	next http.RoundTripper
	h    http.Header
}

func (l *lastHeaders) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := l.next.RoundTrip(r)
	if err == nil {
		l.h = resp.Header
	}
	return resp, err
}

func main() {
	key := os.Getenv("GENRANK_API_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "GENRANK_API_KEY is not set")
		os.Exit(2)
	}
	base := os.Getenv("GENRANK_BASE_URL")
	if base == "" {
		base = "https://www.genrank.com"
	}
	category := "services-restaurant-brands"
	if len(os.Args) > 1 {
		category = os.Args[1]
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	c := genrank.NewClient(base, key)
	seen := &lastHeaders{next: http.DefaultTransport}
	c.HTTP.Transport = seen

	fmt.Println("== 1. categories")
	cats, err := c.Categories(ctx)
	if err != nil {
		fail(err)
	}
	fmt.Printf("   %d in the list\n", len(cats))

	fmt.Printf("== 2. rankings for %q\n", category)
	parsed, raw, err := c.Rankings(ctx, category)
	if err != nil {
		fail(err)
	}
	_ = os.MkdirAll("probe-out", 0o755)
	_ = os.WriteFile(filepath.Join("probe-out", category+".json"), raw, 0o644)
	fmt.Printf("   %q, week %s (compared with %s), %d rows\n", parsed.Name, parsed.WeekStart, parsed.PreviousWeek, len(parsed.Entries))
	for _, e := range parsed.Entries[:min(3, len(parsed.Entries))] {
		fmt.Printf("   %d. %s (%s)\n", e.Rank, e.Name, parsed.TrendOf(e))
	}

	fmt.Printf("== allowance: %s calls a minute, %s left today, %s left this month\n",
		seen.h.Get("X-RateLimit-Limit"), seen.h.Get("X-Quota-Remaining"), seen.h.Get("X-Quota-Month-Remaining"))
}

func fail(err error) {
	fmt.Println("   failed:", err)
	os.Exit(1)
}

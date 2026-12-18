// Command probe checks a GenRank API key and prints what the API returns, so
// the response shape can be confirmed before the first collection. Bodies are
// saved to probe-out/ (git-ignored) for offline work.
//
//	GENRANK_API_KEY=... go run ./cmd/probe [slug]
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"picklist/infrastructure/genrank"
)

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
	slug := "services-restaurant-brands"
	if len(os.Args) > 1 {
		slug = os.Args[1]
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := genrank.NewClient(base, key)
	_ = os.MkdirAll("probe-out", 0o755)

	fmt.Println("== 1. category list")
	cats, err := c.Categories(ctx)
	if err != nil {
		fmt.Println("  not available:", err)
		fmt.Println("  -> put slugs in data/categories.txt")
	} else {
		fmt.Printf("  %d categories, first: %s\n", len(cats), cats[0].Slug)
	}

	fmt.Printf("== 2. rankings for %q\n", slug)
	parsed, raw, err := c.Rankings(ctx, slug)
	if err != nil {
		fmt.Println("  failed:", err)
		os.Exit(1)
	}
	_ = os.WriteFile(filepath.Join("probe-out", slug+".json"), raw, 0o644)
	fmt.Printf("  category=%q entries=%d bytes=%d\n", parsed.Name, len(parsed.Entries), len(raw))
	fmt.Println("  body:", truncate(string(raw), 600))

	fmt.Println("== 3. rate-limit headers")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v2/categories/"+slug+"/rankings?language=ko", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		defer resp.Body.Close()
		found := false
		for k, v := range resp.Header {
			if kl := strings.ToLower(k); strings.Contains(kl, "ratelimit") || strings.Contains(kl, "retry") || strings.Contains(kl, "limit") {
				fmt.Printf("  %s: %s\n", k, strings.Join(v, ","))
				found = true
			}
		}
		if !found {
			fmt.Println("  (none)")
		}
	}
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

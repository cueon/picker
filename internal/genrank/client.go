// Package genrank is the HTTP client for the GenRank.com ranking API.
//
// The response shape below comes from the public example
// (GET /api/v2/categories/{slug}/rankings?language=ko). Fields the example does
// not show are kept in the raw payload that the collector stores unchanged.
package genrank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Ranking struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
}

type CategoryRankings struct {
	Category string    `json:"category"`
	Rankings []Ranking `json:"rankings"`
}

// ErrRateLimited is returned on HTTP 429 so the collector can back off.
var ErrRateLimited = errors.New("genrank: rate limited")

type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Rankings returns the parsed rankings and the untouched response body.
func (c *Client) Rankings(ctx context.Context, slug string) (CategoryRankings, []byte, error) {
	u := fmt.Sprintf("%s/api/v2/categories/%s/rankings?language=ko", c.BaseURL, url.PathEscape(slug))
	body, err := c.get(ctx, u)
	if err != nil {
		return CategoryRankings{}, nil, err
	}
	parsed, err := Parse(body)
	return parsed, body, err
}

func Parse(body []byte) (CategoryRankings, error) {
	var out CategoryRankings
	if err := json.Unmarshal(body, &out); err != nil {
		return CategoryRankings{}, fmt.Errorf("genrank: parse response: %w", err)
	}
	return out, nil
}

// Category is one entry of the category list.
type Category struct {
	Slug string
	Name string
}

// categoryListPaths are tried in order; the list endpoint is not documented in
// the material we had, so discovery is best effort and callers fall back to a
// slug file when it fails.
var categoryListPaths = []string{"/api/v2/categories?language=ko", "/api/v2/categories"}

// Categories lists every category the API knows.
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	var lastErr error
	for _, p := range categoryListPaths {
		body, err := c.get(ctx, c.BaseURL+p)
		if err != nil {
			lastErr = err
			continue
		}
		cats, err := ParseCategories(body)
		if err != nil {
			lastErr = err
			continue
		}
		return cats, nil
	}
	return nil, fmt.Errorf("genrank: category list unavailable: %w", lastErr)
}

// ParseCategories accepts a bare array or an object wrapping one under
// categories / data / items / results, with slug, id or key identifying each
// category.
func ParseCategories(body []byte) ([]Category, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("genrank: parse categories: %w", err)
	}
	list, _ := root.([]any)
	if obj, ok := root.(map[string]any); ok {
		for _, key := range []string{"categories", "data", "items", "results"} {
			if l, ok := obj[key].([]any); ok {
				list = l
				break
			}
		}
	}
	var out []Category
	seen := map[string]bool{}
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		slug := firstString(m, "slug", "id", "key")
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, Category{Slug: slug, Name: firstString(m, "name", "title", "category")})
	}
	if len(out) == 0 {
		return nil, errors.New("genrank: no categories found in response")
	}
	return out, nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("genrank: GET %s returned %d", u, resp.StatusCode)
	}
	return body, nil
}

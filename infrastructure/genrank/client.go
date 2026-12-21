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
	"strconv"
	"time"

	"picklist/domain/ranking"
)

type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Rankings returns the parsed rankings and the untouched response body.
func (c *Client) Rankings(ctx context.Context, slug string) (ranking.Category, []byte, error) {
	// limit=100 is the most one request returns, for the same one request.
	u := fmt.Sprintf("%s/api/v2/categories/%s/rankings?language=ko&limit=100", c.BaseURL, url.PathEscape(slug))
	body, err := c.get(ctx, u)
	if err != nil {
		return ranking.Category{}, nil, err
	}
	parsed, err := Parse(body)
	return parsed, body, err
}

func Parse(body []byte) (ranking.Category, error) {
	var out ranking.Category
	if err := json.Unmarshal(body, &out); err != nil {
		return ranking.Category{}, fmt.Errorf("genrank: parse response: %w", err)
	}
	return out, nil
}

// categoryListPaths are tried in order; the list endpoint is not documented in
// the material we had, so discovery is best effort and callers fall back to a
// slug file when it fails.
var categoryListPaths = []string{"/api/v2/categories?language=ko", "/api/v2/categories"}

// Categories lists every category the API knows.
func (c *Client) Categories(ctx context.Context) ([]ranking.CategoryRef, error) {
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
func ParseCategories(body []byte) ([]ranking.CategoryRef, error) {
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
	var out []ranking.CategoryRef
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
		out = append(out, ranking.CategoryRef{Slug: slug, Name: firstString(m, "name_ko", "name", "title", "category")})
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
		return nil, limitError(resp, body)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("genrank: GET %s returned %d", u, resp.StatusCode)
	}
	return body, nil
}

// limitError reads a 429: QUOTA_EXCEEDED means the day or month is used up,
// anything else is the per-minute limit. Retry-After says how long to wait.
func limitError(resp *http.Response, body []byte) error {
	var parsed struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &parsed)
	wait := time.Minute
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		wait = time.Duration(seconds) * time.Second
	}
	return &ranking.LimitError{Quota: parsed.Code == "QUOTA_EXCEEDED", RetryAfter: wait}
}

// Package ranking holds the shape of what the ranking source returns: one
// ranked list per category, and the list of categories. Both the collector
// and the snapshot read these types, so they live in the domain and the HTTP
// client in infrastructure fills them.
package ranking

import "errors"

// Entry is one row of a category ranking.
type Entry struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
}

// Category is the ranking of one category, as the source prints it.
type Category struct {
	Name    string  `json:"category"`
	Entries []Entry `json:"rankings"`
}

// CategoryRef names a category without its ranking.
type CategoryRef struct {
	Slug string
	Name string
}

// ErrRateLimited means the source asked us to slow down, so callers can back off.
var ErrRateLimited = errors.New("ranking source: rate limited")

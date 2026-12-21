// Package ranking holds the shape of what the ranking source returns: one
// ranked list per category, and the list of categories. Both the collector
// and the snapshot read these types, so they live in the domain and the HTTP
// client in infrastructure fills them.
package ranking

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Entry is one row of a category ranking.
type Entry struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
	// PreviousRank is the rank in the previous kept edition; nil when the
	// entry is new or the two editions are not comparable.
	PreviousRank *int `json:"previous_rank"`
}

// Category is the ranking of one category, as the source prints it.
type Category struct {
	Name         string
	WeekStart    string
	PreviousWeek string
	Entries      []Entry
}

// UnmarshalJSON reads GenRank API v2, where category is an object
// ({"key": ..., "name_ko": ...}), and still accepts a plain string name.
func (c *Category) UnmarshalJSON(data []byte) error {
	var raw struct {
		Category     json.RawMessage `json:"category"`
		WeekStart    string          `json:"week_start"`
		PreviousWeek string          `json:"previous_week"`
		Rankings     []Entry         `json:"rankings"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	name, err := categoryName(raw.Category)
	if err != nil {
		return err
	}
	*c = Category{Name: name, WeekStart: raw.WeekStart, PreviousWeek: raw.PreviousWeek, Entries: raw.Rankings}
	return nil
}

func categoryName(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var object struct {
		Key    string `json:"key"`
		NameKo string `json:"name_ko"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return "", fmt.Errorf("category must be a string or an object: %w", err)
	}
	if object.NameKo != "" {
		return object.NameKo, nil
	}
	return object.Key, nil
}

// Trend is how a rank moved since the previous edition. It is empty when
// there is nothing to compare with.
type Trend string

const (
	TrendUp   Trend = "up"
	TrendDown Trend = "down"
	TrendSame Trend = "same"
	TrendNew  Trend = "new" // not ranked in this category before
)

// TrendOf compares an entry with its previous edition. When no entry of the
// category has a previous rank the whole category is not comparable (a new
// category or a methodology break), and a missing previous rank must not be
// read as "new".
func (c Category) TrendOf(e Entry) Trend {
	if !c.comparable() {
		return ""
	}
	switch {
	case e.PreviousRank == nil:
		return TrendNew
	case e.Rank < *e.PreviousRank:
		return TrendUp
	case e.Rank > *e.PreviousRank:
		return TrendDown
	default:
		return TrendSame
	}
}

func (c Category) comparable() bool {
	for _, e := range c.Entries {
		if e.PreviousRank != nil {
			return true
		}
	}
	return false
}

// Leader is one of the top brands the category list shows for each category.
type Leader struct {
	ID    string  `json:"id"`
	Slug  string  `json:"slug"`
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// CategoryRef is a category as the category list prints it: its place in the
// tree and the top three brands of its current ranking.
type CategoryRef struct {
	Key     string   `json:"key"`
	Name    string   `json:"name_ko"`
	Level   int      `json:"level"`
	Parent  string   `json:"parent_key"` // empty at the top of the tree
	Brands  int      `json:"brands"`     // entities ranked in it
	Leaders []Leader `json:"leaders"`
}

// CategoryList is the response of the category list route.
type CategoryList struct {
	Categories []CategoryRef `json:"categories"`
}

// ErrRateLimited means the key went over its per-minute limit; wait and retry.
var ErrRateLimited = errors.New("ranking source: rate limited")

// ErrQuotaExceeded means the daily or monthly quota is used up; retrying
// before the quota resets only wastes the requests that are left.
var ErrQuotaExceeded = errors.New("ranking source: quota exceeded")

// LimitError is a 429 from the source: which limit was hit and how long to wait.
type LimitError struct {
	Quota      bool
	RetryAfter time.Duration
}

func (e *LimitError) Error() string {
	kind := "rate limited"
	if e.Quota {
		kind = "quota exceeded"
	}
	return fmt.Sprintf("ranking source: %s (retry after %s)", kind, e.RetryAfter)
}

// Is lets errors.Is match ErrRateLimited and ErrQuotaExceeded.
func (e *LimitError) Is(target error) bool {
	if e.Quota {
		return target == ErrQuotaExceeded
	}
	return target == ErrRateLimited
}

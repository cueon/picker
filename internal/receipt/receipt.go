// Package receipt turns a list of product names into receipt lines. It has no
// HTTP or database code, so every rule is tested directly.
package receipt

import (
	"strings"

	"picklist/internal/index"
	"picklist/internal/match"
)

const (
	MaxItems      = 20
	MaxItemLength = 60
)

// Line states. "suggest" means we are not sure enough to print a rank.
const (
	StatusMatched = "matched"
	StatusSuggest = "suggest"
	StatusNone    = "none"
)

// Finder resolves a name to a brand; *match.Matcher implements it.
type Finder interface {
	Find(query string) match.Result
}

// Cards looks up a brand's card; *index.Index implements it.
type Cards interface {
	Card(id string) (index.Card, bool)
}

type Line struct {
	Input      string            `json:"input"`
	Status     string            `json:"status"`
	Brand      *match.Brand      `json:"brand,omitempty"`
	Best       *index.Appearance `json:"best,omitempty"`
	Categories int               `json:"categories,omitempty"`
	Candidates []match.Brand     `json:"candidates,omitempty"`
}

type Summary struct {
	Matched int `json:"matched"`
	Total   int `json:"total"`
}

type Receipt struct {
	Lines   []Line  `json:"lines"`
	Summary Summary `json:"summary"`
}

// Clean trims names, drops blanks and duplicates (by comparison key) and caps
// both the count and the length of each name.
func Clean(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		item := strings.TrimSpace(raw)
		if r := []rune(item); len(r) > MaxItemLength {
			item = string(r[:MaxItemLength])
		}
		k := match.Key(item)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, item)
		if len(out) == MaxItems {
			break
		}
	}
	return out
}

// Build matches every item. Exact, alias and unique partial matches are ranked
// by the brand's best category; anything less certain is only suggested.
func Build(items []string, f Finder, cards Cards) Receipt {
	r := Receipt{Lines: make([]Line, 0, len(items))}
	for _, item := range items {
		line := Line{Input: item, Status: StatusNone}
		res := f.Find(item)
		switch res.Kind {
		case match.Exact, match.Alias, match.Partial:
			if card, ok := cards.Card(res.Brand.ID); ok && len(card.Appearances) > 0 {
				brand, best := res.Brand, card.Appearances[0]
				line.Status, line.Brand, line.Best, line.Categories = StatusMatched, &brand, &best, len(card.Appearances)
				r.Summary.Matched++
			}
		case match.Suggest:
			line.Status, line.Candidates = StatusSuggest, res.Candidates
		}
		r.Lines = append(r.Lines, line)
	}
	r.Summary.Total = len(r.Lines)
	return r
}

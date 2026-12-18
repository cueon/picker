// Package situation turns a checklist of categories ("자취 시작": 냉장고, 세탁기, ...)
// into what the current snapshot recommends for each of them. It is pure: the
// ranking lookup is an interface so the rules are tested without a snapshot.
package situation

import "picklist/domain/index"

// Situation is a life event with a checklist of things to buy.
type Situation struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Desc  string          `json:"desc"`
	Items []SituationItem `json:"-"`
}

// SituationItem is one thing to buy, backed by one GenRank category.
// Service items (streaming, apps) are not sold in shops, so they get no shop link.
type SituationItem struct {
	Label    string
	Category string // GenRank category slug
	Service  bool
}

// PicksPerItem is how many brands are shown for each thing to buy.
const PicksPerItem = 3

// Ranker looks up the best-ranked brands of a category; *index.Index implements it.
type Ranker interface {
	Top(slug string, n int) (index.CategoryTop, bool)
}

type Item struct {
	Label        string       `json:"label"`
	CategoryName string       `json:"categoryName,omitempty"`
	Service      bool         `json:"service"`
	Found        bool         `json:"found"`
	Picks        []index.Pick `json:"picks"`
}

type Result struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Items []Item `json:"items"`
	Found int    `json:"found"` // items that have a ranking this week
}

// Build answers every item from the snapshot. An item whose category is not in
// the snapshot stays in the list with Found=false rather than disappearing, so
// the screen never silently shows a shorter checklist than the one defined.
func Build(s Situation, r Ranker) Result {
	res := Result{ID: s.ID, Name: s.Name, Desc: s.Desc, Items: []Item{}}
	for _, it := range s.Items {
		item := Item{Label: it.Label, Service: it.Service, Picks: []index.Pick{}}
		if top, ok := r.Top(it.Category, PicksPerItem); ok && len(top.Picks) > 0 {
			item.Found = true
			item.CategoryName = top.Name
			item.Picks = top.Picks
			res.Found++
		}
		res.Items = append(res.Items, item)
	}
	return res
}

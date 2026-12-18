// Package index turns ranking rows into a brand-centred view: for every brand,
// the categories it appears in. It is pure so the aggregation rules are tested
// without a database.
package index

import (
	"sort"

	"picklist/domain/match"
)

// Entry is one row of a category ranking.
type Entry struct {
	Category     string // category slug
	CategoryName string
	Rank         int
	Name         string // brand name as the ranking prints it
}

type Appearance struct {
	Category     string `json:"category"`
	CategoryName string `json:"categoryName"`
	Rank         int    `json:"rank"`
	Trend        Trend  `json:"trend,omitempty"`
	PrevRank     int    `json:"prevRank,omitempty"`
}

// Trend is how a rank moved since the previous snapshot. It is empty when
// there is nothing to compare with, for example in the very first week.
type Trend string

const (
	TrendUp   Trend = "up"
	TrendDown Trend = "down"
	TrendSame Trend = "same"
	TrendNew  Trend = "new" // not in this category's ranking last time
)

// trendOf compares ranks; a prev of 0 means the brand was not ranked before.
func trendOf(prev, cur int) Trend {
	switch {
	case prev == 0:
		return TrendNew
	case cur < prev:
		return TrendUp
	case cur > prev:
		return TrendDown
	default:
		return TrendSame
	}
}

type Brand struct {
	ID          string
	Name        string
	Appearances []Appearance // best rank first
}

type Index struct {
	brands     map[string]*Brand
	byCategory map[string][]string // category slug -> brand IDs
	ranked     map[string][]Pick   // category slug -> brands, best rank first
	catNames   map[string]string
	list       []match.Brand
}

// Build groups entries by canonical brand. If a brand is listed twice in one
// category (for example through an alias) only its best rank is kept.
func Build(entries []Entry, aliases match.Aliases) *Index {
	idx := &Index{
		brands: map[string]*Brand{}, byCategory: map[string][]string{},
		ranked: map[string][]Pick{}, catNames: map[string]string{},
	}
	names := map[string]map[string]int{} // brand ID -> display name -> count
	best := map[string]map[string]Appearance{}

	for _, e := range entries {
		id := aliases.Resolve(e.Name)
		if id == "" || e.Rank <= 0 {
			continue
		}
		if names[id] == nil {
			names[id] = map[string]int{}
			best[id] = map[string]Appearance{}
		}
		names[id][e.Name]++
		cur, seen := best[id][e.Category]
		if !seen || e.Rank < cur.Rank {
			best[id][e.Category] = Appearance{Category: e.Category, CategoryName: e.CategoryName, Rank: e.Rank}
		}
	}

	for id, perCat := range best {
		b := &Brand{ID: id, Name: displayName(names[id])}
		for _, a := range perCat {
			b.Appearances = append(b.Appearances, a)
			idx.byCategory[a.Category] = append(idx.byCategory[a.Category], id)
			idx.ranked[a.Category] = append(idx.ranked[a.Category], Pick{Rank: a.Rank, BrandID: id, Name: b.Name})
			idx.catNames[a.Category] = a.CategoryName
		}
		sort.Slice(b.Appearances, func(i, j int) bool {
			ai, aj := b.Appearances[i], b.Appearances[j]
			if ai.Rank != aj.Rank {
				return ai.Rank < aj.Rank
			}
			return ai.Category < aj.Category
		})
		idx.brands[id] = b
		idx.list = append(idx.list, match.Brand{ID: id, Name: b.Name})
	}
	for _, picks := range idx.ranked {
		sort.Slice(picks, func(i, j int) bool {
			if picks[i].Rank != picks[j].Rank {
				return picks[i].Rank < picks[j].Rank
			}
			return picks[i].BrandID < picks[j].BrandID
		})
	}
	sort.Slice(idx.list, func(i, j int) bool { return idx.list[i].ID < idx.list[j].ID })
	return idx
}

// displayName is the spelling used most often; ties go to the shorter, then
// alphabetical, so the result is stable between runs.
func displayName(counts map[string]int) string {
	var best string
	bestN := 0
	for n, c := range counts {
		if c > bestN ||
			(c == bestN && (len([]rune(n)) < len([]rune(best)) || (len([]rune(n)) == len([]rune(best)) && n < best))) {
			best, bestN = n, c
		}
	}
	return best
}

func (i *Index) Brands() []match.Brand { return i.list }
func (i *Index) Len() int              { return len(i.list) }
func (i *Index) Categories() int       { return len(i.byCategory) }

func (i *Index) Brand(id string) (*Brand, bool) {
	b, ok := i.brands[id]
	return b, ok
}

// Pick is one brand in a category ranking.
type Pick struct {
	Rank     int    `json:"rank"`
	BrandID  string `json:"brandId"`
	Name     string `json:"name"`
	Trend    Trend  `json:"trend,omitempty"`
	PrevRank int    `json:"prevRank,omitempty"`
}

// CategoryTop is the best-ranked brands of one category.
type CategoryTop struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Picks []Pick `json:"picks"`
}

// Top returns up to n best-ranked brands of a category; ok is false when the
// category is not in the snapshot.
func (i *Index) Top(slug string, n int) (CategoryTop, bool) {
	picks, ok := i.ranked[slug]
	if !ok {
		return CategoryTop{}, false
	}
	if len(picks) > n {
		picks = picks[:n]
	}
	return CategoryTop{Slug: slug, Name: i.catNames[slug], Picks: append([]Pick(nil), picks...)}, true
}

// Card is the summary shown for one brand.
type Card struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Appearances []Appearance `json:"appearances"`
	Summary     Summary      `json:"summary"`
	CoBrands    []CoBrand    `json:"coBrands"`
}

type Summary struct {
	Categories int     `json:"categories"`
	FirstPlace int     `json:"firstPlace"`
	AvgRank    float64 `json:"avgRank"`
}

// CoBrand is a brand that shares categories with the card's brand.
type CoBrand struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Shared int    `json:"shared"` // number of categories both appear in
}

const maxCoBrands = 5

func (i *Index) Card(id string) (Card, bool) {
	b, ok := i.brands[id]
	if !ok {
		return Card{}, false
	}
	card := Card{ID: b.ID, Name: b.Name, Appearances: b.Appearances}

	sum := 0
	for _, a := range b.Appearances {
		sum += a.Rank
		if a.Rank == 1 {
			card.Summary.FirstPlace++
		}
	}
	card.Summary.Categories = len(b.Appearances)
	if n := len(b.Appearances); n > 0 {
		card.Summary.AvgRank = float64(sum) / float64(n)
	}

	shared := map[string]int{}
	for _, a := range b.Appearances {
		for _, other := range i.byCategory[a.Category] {
			if other != id {
				shared[other]++
			}
		}
	}
	for other, n := range shared {
		card.CoBrands = append(card.CoBrands, CoBrand{ID: other, Name: i.brands[other].Name, Shared: n})
	}
	sort.Slice(card.CoBrands, func(a, c int) bool {
		x, y := card.CoBrands[a], card.CoBrands[c]
		if x.Shared != y.Shared {
			return x.Shared > y.Shared
		}
		return x.ID < y.ID
	})
	if len(card.CoBrands) > maxCoBrands {
		card.CoBrands = card.CoBrands[:maxCoBrands]
	}
	return card, true
}

// ApplyPrevious marks every rank with how it moved since prev, an index built
// from the previous snapshot. A category that prev does not contain is left
// unmarked, because "new" would only mean the category was not collected then.
// It changes the index, so call it before the index is shared.
func (i *Index) ApplyPrevious(prev *Index) {
	last := map[string]map[string]int{} // category -> brand ID -> previous rank
	for slug, picks := range prev.ranked {
		ranks := make(map[string]int, len(picks))
		for _, p := range picks {
			ranks[p.BrandID] = p.Rank
		}
		last[slug] = ranks
	}

	for slug, picks := range i.ranked {
		ranks, known := last[slug]
		if !known {
			continue
		}
		for k := range picks {
			picks[k].PrevRank = ranks[picks[k].BrandID]
			picks[k].Trend = trendOf(picks[k].PrevRank, picks[k].Rank)
		}
	}
	for _, b := range i.brands {
		for k := range b.Appearances {
			a := &b.Appearances[k]
			ranks, known := last[a.Category]
			if !known {
				continue
			}
			a.PrevRank = ranks[b.ID]
			a.Trend = trendOf(a.PrevRank, a.Rank)
		}
	}
}

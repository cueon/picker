// Package situation turns a checklist of categories ("자취 시작": 냉장고, 세탁기, ...)
// into what the current snapshot recommends for each of them. It is pure: the
// ranking lookup is an interface so the rules are tested without a snapshot.
package situation

import (
	"fmt"
	"sort"

	"picker/domain/abroad"
	"picker/domain/index"
	"picker/domain/ranking"
)

// Situation is a life event with a checklist of things to buy.
type Situation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
	// Anchor names the day the situation is about ("입주일", "입학일"). A situation
	// with an anchor can be laid out on a calendar: each item has a Lead.
	Anchor string `json:"anchor,omitempty"`
	// Market is "ja" when each item also shows what the AI services answer when
	// asked in Japanese, for a list of things to buy in Japan.
	Market string          `json:"market,omitempty"`
	Items  []SituationItem `json:"-"`
	// Keywords are other words people type for this situation ("자취" for
	// "자취 시작"), so a search finds the situation as well as single things.
	Keywords []string `json:"-"`
	// Topic marks a checklist made on the spot from a searched word, not one we
	// wrote ahead of time.
	Topic bool `json:"-"`
	// Basis says how a topic was found: BasisQuestions when the questions GenRank
	// asked about each category pointed at it.
	Basis string `json:"-"`
}

// SituationItem is one thing to buy, backed by one GenRank category.
// Service items (streaming, apps) are not sold in shops, so they get no shop link.
type SituationItem struct {
	Label    string
	Category string // GenRank category slug
	Service  bool
	// Lead is how many days before the anchor day to get this. It is our own
	// suggestion (delivery and set-up take time), not something GenRank.com says.
	Lead int
}

// PicksPerItem is how many brands are shown for each thing to buy.
const PicksPerItem = 3

// Ranker looks up the best-ranked brands of a category; *index.Index implements it.
type Ranker interface {
	Top(slug string, n int) (index.CategoryTop, bool)
}

type Item struct {
	Label        string       `json:"label"`
	Category     string       `json:"category,omitempty"` // GenRank category slug, for a link to its page
	CategoryName string       `json:"categoryName,omitempty"`
	Service      bool         `json:"service"`
	Lead         int          `json:"lead,omitempty"` // days before the anchor day to get it
	Found        bool         `json:"found"`
	Picks        []index.Pick `json:"picks"`
	// Asked is a question the AI services were asked about this category, the
	// evidence behind its ranking. It is only there when the questions are known.
	Asked []string `json:"asked,omitempty"`
	// Japanese is the first places when the AI services are asked in Japanese,
	// for a situation whose Market is "ja"; JapaneseWeek is the week measured.
	Japanese     []abroad.Pick `json:"japanese,omitempty"`
	JapaneseWeek string        `json:"japaneseWeek,omitempty"`
	// Agreement is how far the AI services agree on each pick, keyed by BrandID.
	// It is only there once the matrix of the item's category is known.
	Agreement map[string]ranking.Agreement `json:"agreement,omitempty"`
}

// Favorite is a brand that shows up in the top picks of several items of one
// situation, so it is the brand the AI services reach for most in that situation.
type Favorite struct {
	BrandID string `json:"brandId"`
	Name    string `json:"name"`
	Count   int    `json:"count"` // items it appears in
}

type Result struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Desc      string     `json:"desc"`
	Anchor    string     `json:"anchor,omitempty"` // the day the situation is about, when it has one
	Market    string     `json:"market,omitempty"` // "ja" when items also show the Japanese answer
	Items     []Item     `json:"items"`
	Topic     bool       `json:"topic,omitempty"` // made on the spot from a searched word
	Basis     string     `json:"basis,omitempty"` // for a topic: how it was found (BasisQuestions)
	Found     int        `json:"found"`           // items that have a ranking this week
	Favorites []Favorite `json:"favorites"`
	// Changes is what moved since the previous edition, among the shown picks.
	Changes []Change `json:"changes"`

	// What the AI services agree and disagree on, once the matrices are known.
	AIs            []ranking.AI `json:"ais,omitempty"`
	Unanimous      []Highlight  `json:"unanimous"`
	Split          []Highlight  `json:"split"`
	AgreementReady bool         `json:"agreementReady"` // every found item has its matrix
}

// Highlight is a pick worth pointing out: every AI service recommends it, or
// only half of them or fewer do although it ranks in the top picks.
type Highlight struct {
	Item    string `json:"item"`
	BrandID string `json:"brandId"`
	Name    string `json:"name"`
	Rank    int    `json:"rank"`
	Count   int    `json:"count"`
	Total   int    `json:"total"`
	// Cells is what each AI service said, in the order of Result.AIs, so a shared
	// card can show which services recommend the brand.
	Cells []ranking.Cell `json:"cells"`
}

// Matrices gives the matrix of a category when it is known.
type Matrices interface {
	Matrix(categoryKey string) (ranking.Matrix, bool)
}

const maxHighlights = 4

const (
	// minFavoriteItems keeps a single coincidence from being called a favorite.
	minFavoriteItems = 2
	maxFavorites     = 3
)

// Build answers every item from the snapshot. An item whose category is not in
// the snapshot stays in the list with Found=false rather than disappearing, so
// the screen never silently shows a shorter checklist than the one defined.
func Build(s Situation, r Ranker) Result {
	res := Result{ID: s.ID, Name: s.Name, Desc: s.Desc, Anchor: s.Anchor, Market: s.Market, Topic: s.Topic, Basis: s.Basis, Items: []Item{}, Favorites: []Favorite{}, Unanimous: []Highlight{}, Split: []Highlight{}, Changes: []Change{}}
	for _, it := range s.Items {
		item := Item{Label: it.Label, Category: it.Category, Service: it.Service, Lead: it.Lead, Picks: []index.Pick{}}
		if top, ok := r.Top(it.Category, PicksPerItem); ok && len(top.Picks) > 0 {
			item.Found = true
			item.CategoryName = top.Name
			item.Picks = top.Picks
			res.Found++
		}
		res.Items = append(res.Items, item)
	}
	res.Favorites = favorites(res.Items)
	res.Changes = changes(res.Items)
	return res
}

// favorites counts in how many items each brand is among the picks. Ties go to
// the brand with the better combined rank, then to the name, so the order is
// the same on every request.
func favorites(items []Item) []Favorite {
	type tally struct {
		Favorite
		rankSum int
	}
	byBrand := map[string]*tally{}
	for _, it := range items {
		for _, p := range it.Picks {
			t := byBrand[p.BrandID]
			if t == nil {
				t = &tally{Favorite: Favorite{BrandID: p.BrandID, Name: p.Name}}
				byBrand[p.BrandID] = t
			}
			t.Count++
			t.rankSum += p.Rank
		}
	}

	var all []*tally
	for _, t := range byBrand {
		if t.Count >= minFavoriteItems {
			all = append(all, t)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.rankSum != b.rankSum {
			return a.rankSum < b.rankSum
		}
		return a.Name < b.Name
	})

	out := []Favorite{}
	for i := 0; i < len(all) && i < maxFavorites; i++ {
		out = append(out, all[i].Favorite)
	}
	return out
}

// WithAgreement adds, to a result built from the same situation, how far the AI
// services agree on each pick, and lists the unanimous and the split ones. An
// item whose matrix is not known yet is left as it is and AgreementReady stays
// false, so the screen can tell "not yet" from "nobody agrees".
func WithAgreement(res Result, s Situation, m Matrices) Result {
	res.Unanimous, res.Split = []Highlight{}, []Highlight{}
	ready := true
	var unanimous, split []Highlight

	for i := range res.Items {
		item := &res.Items[i]
		if !item.Found || i >= len(s.Items) {
			continue
		}
		matrix, ok := m.Matrix(s.Items[i].Category)
		if !ok {
			ready = false
			continue
		}
		if res.AIs == nil {
			res.AIs = matrix.AIs()
		}
		item.Agreement = map[string]ranking.Agreement{}
		for _, p := range item.Picks {
			a, ok := matrix.For(p.Name)
			if !ok || a.Total < 2 {
				continue
			}
			item.Agreement[p.BrandID] = a
			h := Highlight{Item: item.Label, BrandID: p.BrandID, Name: p.Name, Rank: p.Rank, Count: a.Count, Total: a.Total, Cells: a.Cells}
			switch {
			case a.Count == a.Total:
				unanimous = append(unanimous, h)
			case a.Count*2 <= a.Total:
				split = append(split, h)
			}
		}
	}
	res.AgreementReady = ready

	// Best ranked first among the unanimous; the most divided first among the split.
	sort.SliceStable(unanimous, func(i, j int) bool { return unanimous[i].Rank < unanimous[j].Rank })
	sort.SliceStable(split, func(i, j int) bool { return split[i].Count < split[j].Count })
	res.Unanimous, res.Split = capped(unanimous), capped(split)
	return res
}

func capped(h []Highlight) []Highlight {
	if h == nil {
		return []Highlight{}
	}
	if len(h) > maxHighlights {
		h = h[:maxHighlights]
	}
	return h
}

// Change is a shown pick whose rank moved since the previous edition.
type Change struct {
	Item     string        `json:"item"`
	Name     string        `json:"name"`
	Rank     int           `json:"rank"`
	PrevRank int           `json:"prevRank,omitempty"` // 0 when it was not ranked before
	Trend    ranking.Trend `json:"trend"`
}

// MaxChanges is how many changes are listed, so the list stays a glance.
const MaxChanges = 5

// changes lists the picks that rose, fell or are new, a new first place first,
// then the biggest moves. Ties keep the order of the checklist, so the list is
// the same on every request.
func changes(items []Item) []Change {
	out := []Change{}
	for _, it := range items {
		for _, p := range it.Picks {
			if p.Trend == ranking.TrendUp || p.Trend == ranking.TrendDown || p.Trend == ranking.TrendNew {
				out = append(out, Change{Item: it.Label, Name: p.Name, Rank: p.Rank, PrevRank: p.PrevRank, Trend: p.Trend})
			}
		}
	}
	weight := func(c Change) int {
		w := 0
		if c.Rank == 1 {
			w += 100
		}
		if c.PrevRank > 0 {
			d := c.PrevRank - c.Rank
			if d < 0 {
				d = -d
			}
			w += d
		} else {
			w += 3
		}
		return w
	}
	sort.SliceStable(out, func(a, b int) bool { return weight(out[a]) > weight(out[b]) })
	if len(out) > MaxChanges {
		out = out[:MaxChanges]
	}
	return out
}

// ChangeText says a change in a sentence: "지난주 4위에서 3위로 올랐어요".
func ChangeText(c Change) string {
	switch {
	case c.Trend == ranking.TrendNew:
		return "이번 주 새로 순위에 올랐어요"
	case c.Trend == ranking.TrendUp && c.Rank == 1:
		return fmt.Sprintf("지난주 %d위에서 1위로 올라 1위가 바뀌었어요", c.PrevRank)
	case c.Trend == ranking.TrendUp:
		return fmt.Sprintf("지난주 %d위에서 %d위로 올랐어요", c.PrevRank, c.Rank)
	default:
		return fmt.Sprintf("지난주 %d위에서 %d위로 내려갔어요", c.PrevRank, c.Rank)
	}
}

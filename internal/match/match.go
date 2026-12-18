// Package match resolves free-form brand names to the brands present in the
// ranking data. It is pure: no I/O, so every rule here is covered by tests.
package match

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var parenthetical = regexp.MustCompile(`[(\[（【][^)\]）】]*[)\]）】]`)

// Key turns a display name into the form used for comparison.
// Parenthetical qualifiers such as "(웹소설)" are dropped because users rarely
// type them; width, case, spacing and punctuation differences are ignored.
func Key(name string) string {
	s := norm.NFKC.String(name)
	s = parenthetical.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Aliases maps an alias key to the key of the canonical brand.
type Aliases map[string]string

// NewAliases builds Aliases from "canonical name -> alternative names".
func NewAliases(groups map[string][]string) Aliases {
	a := make(Aliases)
	for canonical, alts := range groups {
		ck := Key(canonical)
		if ck == "" {
			continue
		}
		for _, alt := range alts {
			if k := Key(alt); k != "" && k != ck {
				a[k] = ck
			}
		}
	}
	return a
}

// Resolve returns the canonical key for name.
func (a Aliases) Resolve(name string) string {
	k := Key(name)
	if c, ok := a[k]; ok {
		return c
	}
	return k
}

// Brand is a candidate returned by the matcher. ID is the canonical key.
type Brand struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Kind string

const (
	None    Kind = "none"    // nothing close enough
	Exact   Kind = "exact"   // same key
	Alias   Kind = "alias"   // matched through the alias table
	Partial Kind = "partial" // exactly one brand starts with / contains the query
	Suggest Kind = "suggest" // several or fuzzy candidates; the caller must ask
)

type Result struct {
	Kind       Kind
	Brand      Brand   // set for Exact, Alias, Partial
	Candidates []Brand // set for Suggest
}

const maxCandidates = 3

// Matcher finds brands by name.
type Matcher struct {
	aliases Aliases
	brands  []Brand
	byID    map[string]Brand
}

func New(brands []Brand, aliases Aliases) *Matcher {
	m := &Matcher{aliases: aliases, brands: brands, byID: make(map[string]Brand, len(brands))}
	for _, b := range brands {
		m.byID[b.ID] = b
	}
	return m
}

// Find resolves a user supplied name in four steps: exact key, alias,
// unique prefix/substring, then small edit distance. Anything uncertain comes
// back as Suggest so the UI never states a rank for a guessed brand.
func (m *Matcher) Find(query string) Result {
	k := Key(query)
	if k == "" {
		return Result{Kind: None}
	}
	if b, ok := m.byID[k]; ok {
		return Result{Kind: Exact, Brand: b}
	}
	if c, ok := m.aliases[k]; ok {
		if b, ok := m.byID[c]; ok {
			return Result{Kind: Alias, Brand: b}
		}
	}

	// Short queries match too much ("a" is inside everything).
	if n := len([]rune(k)); n >= 2 {
		var hits []Brand
		for _, b := range m.brands {
			if strings.HasPrefix(b.ID, k) || strings.Contains(b.ID, k) {
				hits = append(hits, b)
			}
		}
		if len(hits) == 1 {
			return Result{Kind: Partial, Brand: hits[0]}
		}
		if len(hits) > 1 {
			sortByCloseness(hits, k)
			return Result{Kind: Suggest, Candidates: firstN(hits, maxCandidates)}
		}
	}

	// "에어팟 프로" contains the brand "에어팟": we cannot be sure it is the same
	// product, so the brand is offered as a suggestion, never ranked.
	if inside := m.containedIn(k); len(inside) > 0 {
		return Result{Kind: Suggest, Candidates: firstN(inside, maxCandidates)}
	}

	if limit := fuzzyLimit(k); limit > 0 {
		type scored struct {
			b Brand
			d int
		}
		var near []scored
		for _, b := range m.brands {
			if d := distance(k, b.ID, limit); d <= limit {
				near = append(near, scored{b, d})
			}
		}
		if len(near) > 0 {
			sort.Slice(near, func(i, j int) bool {
				if near[i].d != near[j].d {
					return near[i].d < near[j].d
				}
				return near[i].b.ID < near[j].b.ID
			})
			out := make([]Brand, 0, maxCandidates)
			for _, s := range near {
				if len(out) == maxCandidates {
					break
				}
				out = append(out, s.b)
			}
			return Result{Kind: Suggest, Candidates: out}
		}
	}
	return Result{Kind: None}
}

// Search returns up to limit brands for autocomplete: prefix hits first.
func (m *Matcher) Search(query string, limit int) []Brand {
	k := Key(query)
	if k == "" {
		return nil
	}
	var prefix, contains []Brand
	for _, b := range m.brands {
		switch {
		case strings.HasPrefix(b.ID, k):
			prefix = append(prefix, b)
		case strings.Contains(b.ID, k):
			contains = append(contains, b)
		}
	}
	sortByCloseness(prefix, k)
	sortByCloseness(contains, k)
	return firstN(append(prefix, contains...), limit)
}

func fuzzyLimit(k string) int {
	switch n := len([]rune(k)); {
	case n >= 6:
		return 2
	case n >= 4:
		return 1
	}
	return 0
}

func sortByCloseness(bs []Brand, k string) {
	sort.Slice(bs, func(i, j int) bool {
		di := len([]rune(bs[i].ID)) - len([]rune(k))
		dj := len([]rune(bs[j].ID)) - len([]rune(k))
		if di != dj {
			return di < dj
		}
		return bs[i].ID < bs[j].ID
	})
}

func firstN(bs []Brand, n int) []Brand {
	if len(bs) > n {
		return bs[:n]
	}
	return bs
}

// distance is the Levenshtein distance on runes, giving up above limit.
func distance(a, b string, limit int) int {
	ra, rb := []rune(a), []rune(b)
	if diff := len(ra) - len(rb); diff > limit || -diff > limit {
		return limit + 1
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			rowMin = min(rowMin, cur[j])
		}
		if rowMin > limit {
			return limit + 1
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// containedIn returns brands whose whole name appears inside k, longest first.
// Names under three characters are ignored because they appear everywhere.
func (m *Matcher) containedIn(k string) []Brand {
	var hits []Brand
	for _, b := range m.brands {
		if len([]rune(b.ID)) >= minContainedLen && strings.Contains(k, b.ID) {
			hits = append(hits, b)
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		li, lj := len([]rune(hits[i].ID)), len([]rune(hits[j].ID))
		if li != lj {
			return li > lj
		}
		return hits[i].ID < hits[j].ID
	})
	return hits
}

const minContainedLen = 3

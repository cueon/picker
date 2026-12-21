// Package directory finds categories by what a person types: part of a
// category name ("청소기"), or a word the names do not contain ("냉장고") that a
// hand-kept term list points at a category. It is pure so the matching rules
// are tested without the API or a database.
package directory

import (
	"sort"
	"strings"
	"unicode"

	"picker/domain/match"
	"picker/domain/ranking"
)

// Why a category was found.
const (
	ViaName = "name" // the query is part of the category's name
	ViaTerm = "term" // the query is a listed word that points at the category
)

// Hit is a category that matches a query.
type Hit struct {
	Category ranking.CategoryRef
	Via      string
	score    int
}

type Directory struct {
	cats    []ranking.CategoryRef
	byKey   map[string]ranking.CategoryRef
	terms   map[string][]string // normalised word -> category keys
	names   []string            // normalised name without spaces, parallel to cats
	spaced  []string            // the same with its word breaks, so "고양이 사료" does not contain "이사"
	isLeaf  map[string]bool
	skipped []string // term targets that are not in the list
}

// New indexes the categories. Only categories that rank something are
// searchable, and a term pointing at a category that is not in the list is
// left out (see Skipped), so a stale term file never produces a dead link.
func New(cats []ranking.CategoryRef, terms map[string][]string) *Directory {
	d := &Directory{byKey: map[string]ranking.CategoryRef{}, terms: map[string][]string{}, isLeaf: map[string]bool{}}
	parents := map[string]bool{}
	for _, c := range cats {
		if c.Parent != "" {
			parents[c.Parent] = true
		}
	}
	for _, c := range cats {
		d.byKey[c.Key] = c
		if c.Brands == 0 {
			continue
		}
		d.cats = append(d.cats, c)
		d.names = append(d.names, match.Key(c.Name))
		d.spaced = append(d.spaced, words(c.Name))
		d.isLeaf[c.Key] = !parents[c.Key]
	}
	for word, keys := range terms {
		w := match.Key(word)
		for _, k := range keys {
			if c, ok := d.byKey[k]; ok && c.Brands > 0 {
				d.terms[w] = append(d.terms[w], k)
			} else {
				d.skipped = append(d.skipped, word+" -> "+k)
			}
		}
	}
	sort.Strings(d.skipped)
	return d
}

// words lowercases a text and keeps only letters, digits and single spaces
// between them. A substring is looked for in this form, so that it cannot
// start in one word and end in the next ("고양이 사료" holds no "이사").
func words(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Skipped lists the "word -> key" term entries that were dropped.
func (d *Directory) Skipped() []string { return d.skipped }

// Len is the number of searchable categories.
func (d *Directory) Len() int { return len(d.cats) }

// Categories returns the searchable categories, in the order of the list.
func (d *Directory) Categories() []ranking.CategoryRef {
	return append([]ranking.CategoryRef(nil), d.cats...)
}

// Get returns a category of the list, searchable or not.
func (d *Directory) Get(key string) (ranking.CategoryRef, bool) {
	c, ok := d.byKey[key]
	return c, ok
}

// minQuery is the shortest query that is searched at all; one character would
// match half of the names.
const minQuery = 2

// Search returns up to limit categories for the query, best first. A whole
// listed term and an exact name come first, then a name that starts with the
// query, then a term that starts with it (still being typed), then a name that
// merely contains it. Among equals a leaf category comes before a group, then
// the one with more brands.
func (d *Directory) Search(query string, limit int) []Hit {
	q := match.Key(query)
	if len([]rune(q)) < minQuery || limit <= 0 {
		return nil
	}
	spacedQ := words(query)
	best := map[string]*Hit{}
	offer := func(c ranking.CategoryRef, via string, score int) {
		if h, ok := best[c.Key]; !ok || score > h.score {
			best[c.Key] = &Hit{Category: c, Via: via, score: score}
		}
	}

	for word, keys := range d.terms {
		var score int
		switch {
		case word == q:
			score = 120
		case strings.HasPrefix(word, q):
			score = 70
		default:
			continue
		}
		for _, k := range keys {
			offer(d.byKey[k], ViaTerm, score)
		}
	}
	for i, c := range d.cats {
		name := d.names[i]
		switch {
		case name == q:
			offer(c, ViaName, 100)
		case strings.HasPrefix(name, q):
			offer(c, ViaName, 80)
		case strings.Contains(d.spaced[i], spacedQ):
			offer(c, ViaName, 60)
		}
	}

	hits := make([]Hit, 0, len(best))
	for _, h := range best {
		hits = append(hits, *h)
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if d.isLeaf[a.Category.Key] != d.isLeaf[b.Category.Key] {
			return d.isLeaf[a.Category.Key]
		}
		if a.Category.Brands != b.Category.Brands {
			return a.Category.Brands > b.Category.Brands
		}
		return a.Category.Key < b.Category.Key
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// Package abroad compares what the AI services recommend when they are asked in
// Korean with what they recommend when asked in Japanese, and tells how often a
// market's own brands come first. It is pure: the brand-to-country table is data.
package abroad

import (
	"regexp"
	"sort"
	"strings"
)

// Country is where a brand comes from, as far as our table knows.
type Country string

const (
	Korea   Country = "KR"
	Japan   Country = "JP"
	Foreign Country = "ETC" // a known brand from neither country
	Unknown Country = ""    // not in the table: never counted as home or abroad
)

var nonName = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// normalize makes names comparable: lower case, no spaces or punctuation.
func normalize(s string) string { return nonName.ReplaceAllString(strings.ToLower(s), "") }

// Origins maps brand names to countries. A name matches when it contains a
// listed word; the longest listed word wins, so "LG 스타일러" is LG's.
type Origins struct {
	words []word
}

type word struct {
	text    string
	country Country
}

// NewOrigins reads a table of country code to brand words. Words shorter than
// two letters are ignored, since they would match inside unrelated names.
func NewOrigins(table map[string][]string) *Origins {
	o := &Origins{}
	for code, names := range table {
		c := Country(strings.ToUpper(code))
		for _, n := range names {
			if t := normalize(n); len([]rune(t)) >= 2 {
				o.words = append(o.words, word{t, c})
			}
		}
	}
	sort.Slice(o.words, func(i, j int) bool {
		if li, lj := len(o.words[i].text), len(o.words[j].text); li != lj {
			return li > lj
		}
		return o.words[i].text < o.words[j].text
	})
	return o
}

// Of returns the country of a brand or product name, or Unknown.
func (o *Origins) Of(name string) Country {
	n := normalize(name)
	for _, w := range o.words {
		if strings.Contains(n, w.text) {
			return w.country
		}
	}
	return Unknown
}

// Pick is one recommended brand in one market.
type Pick struct {
	Rank   int     `json:"rank"`
	Name   string  `json:"name"`
	Origin Country `json:"origin"`
}

// Row is one category as the two markets see it.
type Row struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	KR     []Pick `json:"kr"`
	JP     []Pick `json:"jp"`
	KRWeek string `json:"krWeek,omitempty"`
	JPWeek string `json:"jpWeek,omitempty"`
}

// Count is how often a market's first place is a brand of its own country.
type Count struct {
	Home       int `json:"home"`       // first place is a home brand
	Classified int `json:"classified"` // first place is in the table at all
	Categories int `json:"categories"`
}

// Summary says it for both markets over the same categories.
type Summary struct {
	KR Count `json:"kr"`
	JP Count `json:"jp"`
}

// Tag fills the origin of every pick.
func Tag(o *Origins, picks []Pick) []Pick {
	out := make([]Pick, len(picks))
	for i, p := range picks {
		p.Origin = o.Of(p.Name)
		out[i] = p
	}
	return out
}

// Summarize counts first places. Only categories that both markets have are
// counted, so the two shares describe the same set of categories.
func Summarize(rows []Row) Summary {
	var s Summary
	for _, r := range rows {
		if len(r.KR) == 0 || len(r.JP) == 0 {
			continue
		}
		s.KR.Categories++
		s.JP.Categories++
		count(&s.KR, r.KR[0], Korea)
		count(&s.JP, r.JP[0], Japan)
	}
	return s
}

func count(c *Count, first Pick, home Country) {
	if first.Origin == Unknown {
		return
	}
	c.Classified++
	if first.Origin == home {
		c.Home++
	}
}

package situation

import (
	"sort"
	"strings"

	"picker/domain/match"
)

// Find lists the situations a search query means, best first. A query means a
// situation when it is its name or one of its keywords, when it starts or is
// part of one of them ("캠핑" for "캠핑 입문"), or when it contains one of them
// ("자취 준비물" contains "자취"). Spaces and punctuation do not matter. A query
// of a single letter finds nothing, since it would match half the list.
func Find(list []Situation, query string, limit int) []Situation {
	q := match.Key(query)
	if len([]rune(q)) < 2 {
		return nil
	}
	type scored struct {
		s     Situation
		score int
		order int
	}
	var hits []scored
	for i, s := range list {
		best := 0
		for _, word := range append([]string{s.Name}, s.Keywords...) {
			if sc := score(q, match.Key(word)); sc > best {
				best = sc
			}
		}
		if best > 0 {
			hits = append(hits, scored{s, best, i})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].order < hits[j].order
	})
	var out []Situation
	for _, h := range hits {
		if limit > 0 && len(out) == limit {
			break
		}
		out = append(out, h.s)
	}
	return out
}

func score(q, word string) int {
	switch {
	case word == "":
		return 0
	case q == word:
		return 100
	case strings.HasPrefix(word, q):
		return 80
	case strings.Contains(word, q):
		return 60
	case len([]rune(word)) >= 2 && strings.Contains(q, word):
		return 50
	}
	return 0
}

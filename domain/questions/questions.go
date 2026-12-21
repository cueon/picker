// Package questions finds the things to buy for a situation by looking at the
// questions GenRank asked the AI services about each category. The questions are
// already written the way people ask ("원룸에 달기 좋은 가성비 벽걸이 에어컨",
// "신생아부터 쓸 수 있는 회전형 카시트"), so a word like "원룸" or "신생아" points
// at every category that was asked about it. It is pure: no network, no model,
// only the text, so it costs nothing to run.
package questions

import (
	"math"
	"sort"
	"strings"

	"picker/domain/match"
	"picker/domain/situation"
)

// Category is one category with the questions asked about it.
type Category struct {
	Key       string
	Name      string
	Parent    string
	Questions []string
}

// Index answers which categories a phrase points at.
type Index struct {
	cats  []Category
	texts [][]string // per category, its questions with spaces and punctuation removed
	total int        // all questions
}

// New builds an index. A category without questions can still be found by its name.
func New(cats []Category) *Index {
	ix := &Index{cats: cats, texts: make([][]string, len(cats))}
	for i, c := range cats {
		for _, q := range c.Questions {
			if k := match.Key(q); k != "" {
				ix.texts[i] = append(ix.texts[i], k)
				ix.total++
			}
		}
	}
	return ix
}

// Len is the number of categories.
func (ix *Index) Len() int { return len(ix.cats) }

// Questions is the number of questions behind the index.
func (ix *Index) Questions() int { return ix.total }

// Hit is a category a phrase points at, with how strongly.
type Hit struct {
	Key   string
	Score float64
}

const (
	// commonShare is the share of all questions a fragment may appear in before it
	// says nothing ("추천" is in nearly every question).
	commonShare = 0.08
	// relativeFloor drops a category far behind the best one, so one stray mention
	// does not make the list.
	relativeFloor = 0.45
)

// Search returns the categories the phrase points at, best first, at most limit.
// For each word of the phrase (see situation.TopicWords) it takes the longest
// beginning of the word, at least two letters, that appears in some question
// ("신혼집" -> "신혼"); a word that is rarer counts more, a longer match counts
// more, and a category asked about it several times counts more. When a category
// and its parent both match only the narrower one is kept.
func (ix *Index) Search(phrase string, limit int) []Hit {
	if ix == nil || ix.total == 0 {
		return nil
	}
	scores := map[int]float64{}
	for _, word := range situation.TopicWords(phrase) {
		runes := []rune(match.Key(word))
		for n := len(runes); n >= 2; n-- {
			frag := string(runes[:n])
			df := ix.docFrequency(frag)
			if df == 0 {
				continue
			}
			if float64(df) > float64(ix.total)*commonShare {
				break // too common to mean anything, and shorter would be commoner still
			}
			weight := math.Log(1+float64(ix.total)/float64(df)) * float64(n) / float64(len(runes))
			for i, qs := range ix.texts {
				hits := 0
				for _, q := range qs {
					if strings.Contains(q, frag) {
						hits++
					}
				}
				if hits > 0 {
					scores[i] += weight * (1 + math.Log(float64(hits)))
				}
			}
			break
		}
	}
	if len(scores) == 0 {
		return nil
	}

	parents := map[string]bool{}
	for i := range scores {
		if p := ix.cats[i].Parent; p != "" {
			parents[p] = true
		}
	}
	var hits []Hit
	best := 0.0
	for i, s := range scores {
		if parents[ix.cats[i].Key] {
			continue
		}
		hits = append(hits, Hit{Key: ix.cats[i].Key, Score: s})
		if s > best {
			best = s
		}
	}
	kept := hits[:0]
	for _, h := range hits {
		if h.Score >= relativeFloor*best {
			kept = append(kept, h)
		}
	}
	sort.Slice(kept, func(a, b int) bool {
		if kept[a].Score != kept[b].Score {
			return kept[a].Score > kept[b].Score
		}
		return kept[a].Key < kept[b].Key
	})
	if limit > 0 && len(kept) > limit {
		kept = kept[:limit]
	}
	return kept
}

func (ix *Index) docFrequency(frag string) int {
	n := 0
	for _, qs := range ix.texts {
		for _, q := range qs {
			if strings.Contains(q, frag) {
				n++
			}
		}
	}
	return n
}

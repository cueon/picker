// Package quiz makes "오늘의 AI 맞히기": every day the same few questions, each
// asking which of two brands of one category the AI services recommend more.
// The answer is the ranking the snapshot already holds, so a quiz costs no call.
// It is pure: the ranking lookup is an interface and the day decides the questions.
package quiz

import (
	"math/rand/v2"
	"sort"
	"strings"

	"picker/domain/index"
)

const (
	// Questions is how many a day has.
	Questions = 5
	// pool is how many of the best-ranked brands of a category are looked at.
	pool = 15
	// minPicks is the fewest ranked brands a category needs to make a fair question.
	minPicks = 10
)

// Ranker looks up the best-ranked brands of a category; *index.Index implements it.
type Ranker interface {
	Top(slug string, n int) (index.CategoryTop, bool)
}

// Category is a category a question may be made from.
type Category struct {
	Key  string
	Name string
}

// Brand is one of the two choices.
type Brand struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Question asks which of A and B the AI services recommend more in a category.
// It does not say which is right.
type Question struct {
	Category     string `json:"category"`
	CategoryName string `json:"categoryName"`
	A            Brand  `json:"a"`
	B            Brand  `json:"b"`
}

// Today makes the day's questions. The same seed gives the same questions, so
// everybody gets the same quiz on the same day; categories are shuffled by the
// seed and the first ones that can make a fair question are used.
func Today(r Ranker, cats []Category, seed uint64, n int) []Question {
	sorted := append([]Category(nil), cats...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Key < sorted[j].Key })
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	rng.Shuffle(len(sorted), func(i, j int) { sorted[i], sorted[j] = sorted[j], sorted[i] })

	var out []Question
	for _, c := range sorted {
		if len(out) == n {
			break
		}
		if q, ok := question(r, c, rng); ok {
			out = append(out, q)
		}
	}
	return out
}

// question pairs one of the top three brands with one from the middle of the
// list: far enough apart that there is a right answer, close enough that it is
// not obvious. Which one is on the left is chosen by the seed too.
func question(r Ranker, c Category, rng *rand.Rand) (Question, bool) {
	top, ok := r.Top(c.Key, pool)
	if !ok || len(top.Picks) < minPicks {
		return Question{}, false
	}
	hi := top.Picks[rng.IntN(3)]
	lo := top.Picks[5+rng.IntN(len(top.Picks)-5)]
	if same(hi.Name, lo.Name) {
		return Question{}, false
	}
	a, b := Brand{hi.BrandID, hi.Name}, Brand{lo.BrandID, lo.Name}
	if rng.IntN(2) == 0 {
		a, b = b, a
	}
	return Question{Category: c.Key, CategoryName: top.Name, A: a, B: b}, true
}

// same tells names that are one brand written twice ("Dyson" and "Dyson V15").
func same(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.Contains(a, b) || strings.Contains(b, a)
}

// Answer is the truth about a question once it is answered.
type Answer struct {
	Correct bool   `json:"correct"`
	Winner  string `json:"winner"` // brand id the AI services recommend more
	ARank   int    `json:"aRank"`
	BRank   int    `json:"bRank"`
}

// Judge checks a pick against the ranking. ok is false when either brand is not
// ranked in the category, which means the question does not belong to this week.
func Judge(r Ranker, category, a, b, pick string) (Answer, bool) {
	top, ok := r.Top(category, 1000)
	if !ok || (pick != a && pick != b) {
		return Answer{}, false
	}
	ranks := map[string]int{}
	for _, p := range top.Picks {
		ranks[p.BrandID] = p.Rank
	}
	ra, okA := ranks[a]
	rb, okB := ranks[b]
	if !okA || !okB || ra == rb {
		return Answer{}, false
	}
	winner := a
	if rb < ra {
		winner = b
	}
	return Answer{Correct: pick == winner, Winner: winner, ARank: ra, BRank: rb}, true
}

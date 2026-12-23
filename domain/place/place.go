// Package place turns what GenRank.com measured for a regional question ("서초
// 카페 추천해 줘") into a short list of places and how many AI services named
// each one. It is pure: the response is read into Input elsewhere.
package place

import "sort"

// Input is the part of a regional question's result this package needs.
type Input struct {
	Slug     string
	Question string
	Week     string // the week of the latest answers
	From, To string // the four weeks the counts cover
	Entities []Entity
	// Responses are the latest answers, one per AI service that answered.
	Responses []Response
	// Cells are the counts of each place per AI service over four weeks.
	Cells []Cell
}

type Entity struct{ ID, Name string }

type Response struct {
	Model string
	Named []string // entity ids the answer recommends
}

type Cell struct {
	EntityID string
	Model    string
	Trials   int
	Mentions int
	MeanRank float64 // 0 when never named
}

// Venue is one place and how often the AI services named it.
type Venue struct {
	Name string `json:"name"`
	// Now is how many of the AI services named it in their latest answer.
	Now int `json:"now"`
	// Mentions out of Trials is how often it was named in the last four weeks,
	// over every service and every time the question was asked.
	Mentions int `json:"mentions"`
	Trials   int `json:"trials"`
	// MeanRank is the average place it was given when named (1 is first).
	MeanRank float64 `json:"meanRank,omitempty"`
}

// Board is the short list kept for one region and one kind of place.
type Board struct {
	Slug     string  `json:"slug"`
	Question string  `json:"question"`
	Week     string  `json:"week"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	Asked    int     `json:"asked"` // AI services that answered in the latest week
	Venues   []Venue `json:"venues"`
}

// Summarize keeps the `top` places that most AI services named in their latest
// answers, then the ones named most often over four weeks, then the ones given
// the better place. A place nobody named in either is left out.
func Summarize(in Input, top int) Board {
	names := map[string]string{}
	for _, e := range in.Entities {
		names[e.ID] = e.Name
	}
	now := map[string]map[string]bool{}
	for _, r := range in.Responses {
		for _, id := range r.Named {
			if now[id] == nil {
				now[id] = map[string]bool{}
			}
			now[id][r.Model] = true
		}
	}
	type sum struct {
		mentions, trials int
		rankWeight       float64
		rankMentions     int
	}
	cells := map[string]*sum{}
	for _, c := range in.Cells {
		s := cells[c.EntityID]
		if s == nil {
			s = &sum{}
			cells[c.EntityID] = s
		}
		s.mentions += c.Mentions
		s.trials += c.Trials
		if c.Mentions > 0 && c.MeanRank > 0 {
			s.rankWeight += c.MeanRank * float64(c.Mentions)
			s.rankMentions += c.Mentions
		}
	}
	var venues []Venue
	seen := map[string]bool{}
	add := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		name := names[id]
		s := cells[id]
		v := Venue{Name: name, Now: len(now[id])}
		if s != nil {
			v.Mentions, v.Trials = s.mentions, s.trials
			if s.rankMentions > 0 {
				v.MeanRank = round1(s.rankWeight / float64(s.rankMentions))
			}
		}
		if name == "" || (v.Now == 0 && v.Mentions == 0) {
			return
		}
		venues = append(venues, v)
	}
	for id := range now {
		add(id)
	}
	for id := range cells {
		add(id)
	}
	sort.SliceStable(venues, func(i, j int) bool {
		a, b := venues[i], venues[j]
		if a.Now != b.Now {
			return a.Now > b.Now
		}
		if a.Mentions != b.Mentions {
			return a.Mentions > b.Mentions
		}
		if (a.MeanRank == 0) != (b.MeanRank == 0) {
			return a.MeanRank != 0
		}
		if a.MeanRank != b.MeanRank {
			return a.MeanRank < b.MeanRank
		}
		return a.Name < b.Name
	})
	if top > 0 && len(venues) > top {
		venues = venues[:top]
	}
	if venues == nil {
		venues = []Venue{}
	}
	return Board{Slug: in.Slug, Question: in.Question, Week: in.Week, From: in.From, To: in.To, Asked: len(in.Responses), Venues: venues}
}

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}

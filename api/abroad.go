package api

import (
	"net/http"
	"sort"

	"picker/application/abroadsync"
	"picker/domain/abroad"
)

// Abroad gives the categories' answers in the other language; *abroadsync.Syncer implements it.
type Abroad interface {
	All() map[string]abroadsync.Entry
}

// abroadPicks is how many places of each market the page shows.
const abroadPicks = 3

type abroadPage struct {
	Ready   bool           `json:"ready"`
	KRWeek  string         `json:"krWeek"`
	JPWeeks []string       `json:"jpWeeks"`
	Rows    []abroad.Row   `json:"rows"`
	Summary abroad.Summary `json:"summary"`
}

// buildAbroad lines up, for the categories the situations use, what the AI
// services answer in Korean (the weekly snapshot) and in Japanese (stored by
// the abroad syncer). A category without a Japanese answer yet is left out.
func (h *Handler) buildAbroad(krWeek string, krTop func(key string, n int) ([]abroad.Pick, string, bool)) abroadPage {
	page := abroadPage{KRWeek: krWeek, Rows: []abroad.Row{}, JPWeeks: []string{}}
	if h.Abroad == nil || h.Origins == nil {
		return page
	}
	jp := h.Abroad.All()
	weeks := map[string]bool{}
	seen := map[string]bool{}
	for _, sit := range h.Situations {
		for _, key := range categoryKeys(sit) {
			if seen[key] {
				continue
			}
			seen[key] = true
			kr, label, ok := krTop(key, abroadPicks)
			entry, has := jp[key]
			if !ok || !has || len(entry.Category.Entries) == 0 {
				continue
			}
			var jpPicks []abroad.Pick
			for i, e := range entry.Category.Entries {
				if i >= abroadPicks {
					break
				}
				jpPicks = append(jpPicks, abroad.Pick{Rank: e.Rank, Name: e.Name})
			}
			row := abroad.Row{
				Key: key, Label: label,
				KR: abroad.Tag(h.Origins, kr), JP: abroad.Tag(h.Origins, jpPicks),
				KRWeek: krWeek, JPWeek: entry.Category.WeekStart,
			}
			page.Rows = append(page.Rows, row)
			if entry.Category.WeekStart != "" {
				weeks[entry.Category.WeekStart] = true
			}
		}
	}
	for w := range weeks {
		page.JPWeeks = append(page.JPWeeks, w)
	}
	sort.Strings(page.JPWeeks)
	page.Summary = abroad.Summarize(page.Rows)
	page.Ready = len(page.Rows) > 0
	return page
}

func (h *Handler) abroadPage(r *http.Request) (abroadPage, bool) {
	s := h.State.Current()
	if s == nil {
		return abroadPage{}, false
	}
	return h.buildAbroad(s.Week, func(key string, n int) ([]abroad.Pick, string, bool) {
		top, ok := s.Index.Top(key, n)
		if !ok || len(top.Picks) == 0 {
			return nil, "", false
		}
		picks := make([]abroad.Pick, 0, len(top.Picks))
		for _, p := range top.Picks {
			picks = append(picks, abroad.Pick{Rank: p.Rank, Name: p.Name})
		}
		return picks, top.Name, true
	}), true
}

func (h *Handler) abroad(w http.ResponseWriter, r *http.Request) {
	page, ok := h.abroadPage(r)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "순위 데이터를 처음 모으는 중이에요. 몇 분 뒤에 다시 와 주세요.")
		return
	}
	writeCached(w, r, page, dataMaxAge)
}

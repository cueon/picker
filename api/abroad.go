package api

import (
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"

	"picker/application/abroadsync"
	"picker/domain/abroad"
	"picker/domain/situation"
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

// headline says in one sentence how often each market's own brands come first.
func headline(s abroad.Summary) string {
	if s.KR.Classified == 0 || s.JP.Classified == 0 {
		return ""
	}
	return fmt.Sprintf("한국어로 물으면 AI의 1위가 한국 브랜드인 카테고리는 %d개 중 %d개, 일본어로 물으면 1위가 일본 브랜드인 카테고리는 %d개 중 %d개입니다.",
		s.KR.Classified, s.KR.Home, s.JP.Classified, s.JP.Home)
}

const abroadCaveat = "국적은 Picker가 직접 적은 표로 정했고 표에 없는 브랜드는 세지 않았습니다. 한국과 일본은 측정 주와 집계 방법이 달라서 순위를 그대로 견주는 것이 아니라, 각 나라 AI가 꼽은 1위가 어느 나라 브랜드인지를 봅니다."

// abroadSite is the page of the comparison, with the text a visitor and a search engine read first.
func (h *Handler) abroadSite() pageData {
	var b strings.Builder
	b.WriteString(`<h1>AI도 자국 브랜드를 밀까요</h1>`)
	b.WriteString(`<p>같은 물건을 한국어로 물을 때와 일본어로 물을 때 AI 서비스가 꼽는 브랜드를 나란히 놓았어요. 순위는 GenRank.com 데이터입니다.</p>`)
	if page, ok := h.abroadPage(nil); ok && page.Ready {
		if hl := headline(page.Summary); hl != "" {
			b.WriteString(`<p>` + html.EscapeString(hl) + `</p>`)
		}
		b.WriteString(`<ul>`)
		for _, r := range page.Rows {
			b.WriteString(`<li>` + html.EscapeString(r.Label) + `: 한국어 1위 ` + html.EscapeString(r.KR[0].Name) + `, 일본어 1위 ` + html.EscapeString(r.JP[0].Name) + `</li>`)
		}
		b.WriteString(`</ul>`)
		b.WriteString(`<p>` + html.EscapeString(abroadCaveat) + `</p>`)
		b.WriteString(`<p>이 차이를 쓸 곳: <a href="/situation/japan-trip/">일본 여행 쇼핑</a>은 항목마다 일본어 AI의 1위를 한국어 1위와 나란히 보여 줍니다.</p>`)
		b.WriteString(`<p>출처: GenRank.com, 한국 기준 ` + html.EscapeString(page.KRWeek) + `.</p>`)
	}
	return pageData{
		shell: "/abroad/index.html",
		title: "AI도 자국 브랜드를 밀까요: 한국어와 일본어로 물은 AI의 1위 | Picker",
		desc:  "같은 물건을 한국어와 일본어로 물을 때 AI가 꼽는 브랜드를 나란히 보여 줍니다. 순위는 GenRank.com 데이터입니다.",
		path:  "/abroad/",
		image: "/og/abroad/main.png",
		body:  b.String(),
	}
}

// abroadExamples picks the rows that show the finding best: those where the
// Korean first place is a Korean brand and the Japanese first place a Japanese
// one come first, then the rest in order.
func abroadExamples(rows []abroad.Row, n int) []abroad.Row {
	var out, rest []abroad.Row
	for _, r := range rows {
		if len(r.KR) == 0 || len(r.JP) == 0 {
			continue
		}
		if r.KR[0].Origin == abroad.Korea && r.JP[0].Origin == abroad.Japan {
			out = append(out, r)
		} else {
			rest = append(rest, r)
		}
	}
	out = append(out, rest...)
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// evidence lists the examples as items: "대형 가전: 한국어 1위 LG전자(한국), 일본어 1위 パナソニック(일본)".
func evidence(rows []abroad.Row) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("<li>" + html.EscapeString(r.Label) + ": 한국어 1위 " + html.EscapeString(r.KR[0].Name) + originNote(r.KR[0].Origin) +
			", 일본어 1위 " + html.EscapeString(r.JP[0].Name) + originNote(r.JP[0].Origin) + "</li>")
	}
	return b.String()
}

func originNote(o abroad.Country) string {
	switch o {
	case abroad.Korea:
		return "(한국 브랜드)"
	case abroad.Japan:
		return "(일본 브랜드)"
	case abroad.Foreign:
		return "(그 밖의 나라)"
	}
	return ""
}

// withJapanese adds, to each item of a situation that asks for it, the first
// places the AI services gave when asked in Japanese. An item without a stored
// answer yet is left as it is.
func (h *Handler) withJapanese(sit situation.Situation, res situation.Result) situation.Result {
	if sit.Market != "ja" || h.Abroad == nil || h.Origins == nil {
		return res
	}
	jp := h.Abroad.All()
	items := make([]situation.Item, len(res.Items))
	copy(items, res.Items)
	for i := range items {
		entry, ok := jp[items[i].Category]
		if !ok || len(entry.Category.Entries) == 0 {
			continue
		}
		var picks []abroad.Pick
		for j, e := range entry.Category.Entries {
			if j >= abroadPicks {
				break
			}
			picks = append(picks, abroad.Pick{Rank: e.Rank, Name: e.Name})
		}
		items[i].Japanese = abroad.Tag(h.Origins, picks)
		items[i].JapaneseWeek = entry.Category.WeekStart
	}
	res.Items = items
	return res
}

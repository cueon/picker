package api

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"picker/application/placesync"
	"picker/domain/place"
)

// Places gives the stored boards of places; *placesync.Syncer implements it.
type Places interface {
	All() map[string]placesync.Entry
}

// boardView is one kind of place in one region, as the pages and the API show it.
type boardView struct {
	Kind  place.Kind  `json:"kind"`
	Board place.Board `json:"board"`
}

type regionView struct {
	place.Region
	Kinds []string `json:"kinds"` // keys of the kinds that have a board
}

func (h *Handler) region(slug string) (place.Region, bool) {
	for _, r := range h.Regions {
		if r.Slug == slug {
			return r, true
		}
	}
	return place.Region{}, false
}

// boardsOf lists the boards stored for a region, in the order of place.Kinds.
func (h *Handler) boardsOf(region string) []boardView {
	if h.Places == nil {
		return nil
	}
	all := h.Places.All()
	var out []boardView
	for _, k := range place.Kinds {
		if e, ok := all[placesync.Key(region, k.Key)]; ok && len(e.Board.Venues) > 0 {
			out = append(out, boardView{Kind: k, Board: e.Board})
		}
	}
	return out
}

// GET /api/places: the regions that have at least one board, with where they are.
func (h *Handler) places(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Ready   bool         `json:"ready"`
		Kinds   []place.Kind `json:"kinds"`
		Regions []regionView `json:"regions"`
	}{Kinds: place.Kinds, Regions: []regionView{}}
	for _, reg := range h.Regions {
		boards := h.boardsOf(reg.Slug)
		if len(boards) == 0 {
			continue
		}
		v := regionView{Region: reg, Kinds: []string{}}
		for _, b := range boards {
			v.Kinds = append(v.Kinds, b.Kind.Key)
		}
		out.Regions = append(out.Regions, v)
	}
	out.Ready = len(out.Regions) > 0
	writeCached(w, r, out, dataMaxAge)
}

// GET /api/places/{region}: the places the AI services name in that region.
func (h *Handler) placesOf(w http.ResponseWriter, r *http.Request) {
	reg, ok := h.region(r.PathValue("region"))
	if !ok {
		writeError(w, http.StatusNotFound, "알 수 없는 지역입니다.")
		return
	}
	boards := h.boardsOf(reg.Slug)
	if len(boards) == 0 {
		writeError(w, http.StatusNotFound, "이 지역의 추천 장소를 아직 모으지 못했어요. 며칠 뒤에 다시 와 주세요.")
		return
	}
	if boards == nil {
		boards = []boardView{}
	}
	writeCached(w, r, map[string]any{"region": reg, "boards": boards}, dataMaxAge)
}

// naverMap is a search on the map for a place in a region.
func naverMap(region, name string) string {
	return "https://map.naver.com/p/search/" + url.PathEscape(region+" "+name)
}

// venueLine says how many AI services named a place, in words a visitor can check.
func venueLine(v place.Venue, asked int) string {
	var parts []string
	if asked > 0 {
		parts = append(parts, fmt.Sprintf("이번 주 AI %d곳 중 %d곳이 꼽았어요", asked, v.Now))
	}
	if v.Trials > 0 {
		parts = append(parts, fmt.Sprintf("최근 4주 %d번 중 %d번 언급", v.Trials, v.Mentions))
	}
	return strings.Join(parts, ", ")
}

// placePage is the page of one region: which places the AI services name for
// each kind, with the text a visitor and a search engine read first.
func (h *Handler) placePage(slug string) (pageData, bool) {
	reg, ok := h.region(slug)
	if !ok {
		return pageData{}, false
	}
	boards := h.boardsOf(reg.Slug)
	if len(boards) == 0 {
		return pageData{}, false
	}
	var b strings.Builder
	var labels, firsts []string
	for _, v := range boards {
		labels = append(labels, v.Kind.Label)
	}
	b.WriteString(`<h1>` + html.EscapeString(reg.Name) + ` ` + html.EscapeString(strings.Join(labels, ", ")) + ` AI 추천</h1>`)
	b.WriteString(`<p>` + html.EscapeString(reg.Name) + `에서 AI 서비스가 많이 꼽은 곳이에요. 질문마다 AI 6곳에 물어 이번 주 답과 최근 4주 동안 언급된 횟수를 그대로 셌습니다. 오늘 날씨에 맞는 곳을 먼저 보려면 <a href="/">첫 화면</a>에서 열어 보세요.</p>`)
	for _, v := range boards {
		b.WriteString(`<h2>` + html.EscapeString(v.Kind.Label) + `</h2>`)
		if v.Board.Question != "" {
			b.WriteString(`<p>AI에게 이렇게 물었어요: "` + html.EscapeString(v.Board.Question) + `"</p>`)
		}
		b.WriteString(`<ol>`)
		for i, ven := range v.Board.Venues {
			if i == 0 {
				firsts = append(firsts, v.Kind.Label+" "+ven.Name)
			}
			fmt.Fprintf(&b, `<li>%s: %s (<a href="%s">지도에서 찾기</a>)</li>`, html.EscapeString(ven.Name), html.EscapeString(venueLine(ven, v.Board.Asked)), html.EscapeString(naverMap(reg.Name, ven.Name)))
		}
		b.WriteString(`</ol>`)
		b.WriteString(`<p><a href="` + genRankPage(v.Kind.Key) + `">GenRank.com에서 이 카테고리 보기</a>, 기준 ` + html.EscapeString(v.Board.Week) + `.</p>`)
	}
	b.WriteString(`<p>순서는 이번 주 답에서 꼽은 AI가 많은 곳, 최근 4주 언급이 많은 곳 차례로 Picker가 정했습니다. 순위는 AI가 많이 추천한 정도이며 가게의 품질이나 영업 여부는 아닙니다. 출처: <a href="https://www.genrank.com/">GenRank.com</a>.</p>`)
	desc := reg.Name + "에서 AI가 많이 꼽은 곳: " + strings.Join(firsts, ", ") + ". 데이터 출처: GenRank.com"
	return pageData{
		shell: "/place/index.html",
		title: reg.Name + " " + strings.Join(labels, ", ") + " AI 추천 | Picker",
		desc:  clip(desc, 150),
		path:  "/place/" + url.PathEscape(reg.Slug) + "/",
		image: "/og/place/" + url.PathEscape(reg.Slug) + ".png",
		body:  b.String(),
	}, true
}

// placeCard is the preview picture of a region's page.
func (h *Handler) placeCard(slug, foot string) (card, bool) {
	reg, ok := h.region(slug)
	if !ok {
		return card{}, false
	}
	boards := h.boardsOf(reg.Slug)
	if len(boards) == 0 {
		return card{}, false
	}
	c := card{Title: reg.Name + " AI 추천 장소", Foot: foot}
	for _, v := range boards {
		if len(v.Board.Venues) > 0 {
			c.Lines = append(c.Lines, v.Kind.Label+": "+v.Board.Venues[0].Name)
		}
	}
	return c, true
}

// placeSlugs lists the regions that have a page, for the sitemap.
func (h *Handler) placeSlugs() []string {
	var out []string
	for _, r := range h.Regions {
		if len(h.boardsOf(r.Slug)) > 0 {
			out = append(out, r.Slug)
		}
	}
	sort.Strings(out)
	return out
}

// placeLinks lists the regions with places, each with the first place of every
// kind, for the first HTML of the home page. Empty until boards are stored.
func (h *Handler) placeLinks() string {
	slugs := h.placeSlugs()
	if len(slugs) == 0 {
		return ""
	}
	order := map[string]int{}
	for i, r := range h.Regions {
		order[r.Slug] = i
	}
	sort.Slice(slugs, func(i, j int) bool { return order[slugs[i]] < order[slugs[j]] })
	var b strings.Builder
	b.WriteString(`<h2>동네별 AI 추천 장소</h2><ul>`)
	for _, slug := range slugs {
		reg, _ := h.region(slug)
		var firsts []string
		for _, v := range h.boardsOf(slug) {
			firsts = append(firsts, v.Kind.Label+" "+v.Board.Venues[0].Name)
		}
		b.WriteString(`<li><a href="/place/` + url.PathEscape(slug) + `/">` + html.EscapeString(reg.Name) + `</a>: ` + html.EscapeString(strings.Join(firsts, ", ")) + `</li>`)
	}
	b.WriteString(`</ul>`)
	return b.String()
}

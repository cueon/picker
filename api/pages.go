package api

import (
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"picker/application/snapshot"
	"picker/domain/abroad"
	"picker/domain/situation"
)

// genRankPage is where a category is shown on GenRank.com, the source of the data.
func genRankPage(category string) string {
	return "https://www.genrank.com/en-us/c/" + url.PathEscape(category)
}

// pageData is what the server adds to an HTML shell of the web UI.
type pageData struct {
	shell    string // path of the shell in the web UI, "/index.html"
	title    string
	desc     string
	path     string // the page's own path, for the canonical address
	body     string // HTML, already escaped
	image    string // path of the preview picture of this page, when it has its own
	redirect string // set instead of the rest to send the visitor to the address with a slash
}

// pageFor decides whether a request is for a page the server fills in itself.
// Situations and categories have an address of their own ("/situation/living-alone/"),
// so each can be opened, shared and indexed by itself. The script of the page
// still runs and shows the live version; this is what is in the HTML before it does.
func (h *Handler) pageFor(r *http.Request) (pageData, bool) {
	p := r.URL.Path
	switch {
	case p == "/":
		return h.homePage(), true
	case p == "/quiz/":
		return h.quizPage(), true
	case p == "/abroad/":
		return h.abroadSite(), true
	case strings.HasPrefix(p, "/place/") && strings.Count(p, "/") == 3 && strings.HasSuffix(p, "/"):
		return h.placePage(strings.Trim(strings.TrimPrefix(p, "/place/"), "/"))
	case strings.HasPrefix(p, "/brand/") && strings.Count(p, "/") == 3 && strings.HasSuffix(p, "/"):
		return h.brandPage(strings.Trim(strings.TrimPrefix(p, "/brand/"), "/"))
	case strings.HasPrefix(p, "/situation/") && strings.Count(p, "/") == 3 && strings.HasSuffix(p, "/"):
		return h.situationPage(r, strings.Trim(strings.TrimPrefix(p, "/situation/"), "/"))
	case strings.HasPrefix(p, "/category/") && strings.Count(p, "/") == 3 && strings.HasSuffix(p, "/"):
		return h.categoryPage(r, strings.Trim(strings.TrimPrefix(p, "/category/"), "/"))
	case (strings.HasPrefix(p, "/situation/") || strings.HasPrefix(p, "/category/") || strings.HasPrefix(p, "/brand/") || strings.HasPrefix(p, "/place/")) && strings.Count(p, "/") == 2 && !strings.HasSuffix(p, "/"):
		return pageData{redirect: p + "/" + queryOf(r)}, true
	}
	return pageData{}, false
}

const homeTitle = "Picker: 오늘 어디 가지, 뭐 사지? AI한테 물어봐요"

func (h *Handler) homePage() pageData {
	st := h.State.Current()
	var b strings.Builder
	b.WriteString(`<h1>오늘 어디 가지? 날씨 보고 AI가 꼽은 동네 장소</h1>`)
	b.WriteString(`<p>지금 날씨에 맞춰 우리 동네에서 AI 6곳이 많이 꼽은 카페, 스터디카페, 캠핑장, 골프장을 골라 드려요. 동네를 고르거나 "내 위치로 찾기"를 누르면 그 동네의 지금 날씨를 보고, 비나 눈, 추위나 더위, 센 바람에는 실내인 곳을, 날씨가 좋으면 야외인 곳을 먼저 보여 줍니다. 실내와 야외를 나눈 것과 이 기준은 Picker가 정했습니다. 내 위치는 이 브라우저 안에서만 쓰고 서버로 보내지 않습니다.</p>`)
	b.WriteString(h.placeLinks())
	if page, ok := h.abroadPage(nil); ok && page.Ready {
		if hl := headline(page.Summary); hl != "" {
			b.WriteString(`<p><a href="/abroad/">AI는 묻는 언어의 나라 브랜드를 많이 꼽아요</a>: ` + html.EscapeString(hl) + ` 같은 물건을 한국어와 일본어로 물어 GenRank.com 순위를 나란히 놓았어요. 근거로 카테고리 몇 개를 보면 다음과 같습니다.</p><ul>` + evidence(abroadExamples(page.Rows, 4)) + `</ul><p>` + html.EscapeString(abroadCaveat) + `</p>`)
		}
	}
	b.WriteString(`<p>입주일이나 입학일 같은 날짜를 정하면, 살 것을 언제까지 챙길지 날짜로 펼쳐 캘린더 파일로 내려받거나 구독할 수 있어요. 일정마다 그 주 AI가 가장 많이 추천한 브랜드가 적힙니다. 챙길 시점은 배송과 설치에 걸리는 시간을 생각해 Picker가 정한 권장값입니다.</p>`)
	b.WriteString(`<h2>살 것 정리하기</h2><p>이사, 입학, 캠핑처럼 살 게 많을 때 항목마다 AI가 가장 많이 추천한 브랜드를 영수증 모양 체크리스트로 보여 드려요.</p><ul>`)
	var moved []string
	for _, sit := range h.Situations {
		b.WriteString(`<li><a href="/situation/` + url.PathEscape(sit.ID) + `/">` + html.EscapeString(sit.Name) + `</a>: ` + html.EscapeString(sit.Desc))
		fmt.Fprintf(&b, ", %d개 항목", len(sit.Items))
		if st != nil {
			res := situation.Build(sit, st.Index)
			b.WriteString(`<ul>`)
			for i, it := range res.Items {
				if !it.Found || len(it.Picks) == 0 || i >= len(sit.Items) {
					continue
				}
				b.WriteString(`<li>` + html.EscapeString(it.Label) + ` AI 1위: ` + html.EscapeString(it.Picks[0].Name) + itemLinks(sit.Items[i], it.Picks[0].Name) + `</li>`)
			}
			b.WriteString(`</ul>`)
			for _, c := range res.Changes {
				moved = append(moved, "<li>"+html.EscapeString(c.Item+" "+c.Name)+": "+situation.ChangeText(c)+"</li>")
			}
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	if len(moved) > 0 {
		if len(moved) > situation.MaxChanges {
			moved = moved[:situation.MaxChanges]
		}
		b.WriteString(`<h2>이번 주 달라진 것</h2><ul>` + strings.Join(moved, "") + `</ul>`)
	}
	b.WriteString(`<p><a href="/quiz/">오늘의 AI 맞히기</a></p>`)
	b.WriteString(`<p>체크리스트의 항목을 샀다고 표시하면 이 브라우저에 저장되어, 다음에 열어도 이어서 볼 수 있고 주가 바뀐 뒤 다시 열면 바뀐 1위도 알려 드려요.</p>`)
	b.WriteString(`<p>물건, 카테고리, 브랜드를 검색하면 AI가 많이 추천한 순서로 보여 드려요.`)
	b.WriteString(sourceLine(st) + `</p>`)
	return pageData{shell: "/index.html", title: homeTitle, path: "/", body: b.String()}
}

// topNames lists the first-ranked brand of each found item: "노트북 LG 그램, 필기구 라미 사파리".
func topNames(res situation.Result) string {
	var parts []string
	for _, it := range res.Items {
		if it.Found && len(it.Picks) > 0 {
			parts = append(parts, it.Label+" "+it.Picks[0].Name)
		}
	}
	return strings.Join(parts, ", ")
}

// itemLinks are the two things to do next with a pick: look for it in a shop
// (only for things that are sold in shops), and see its category on GenRank.com.
func itemLinks(item situation.SituationItem, brand string) string {
	out := " ("
	if strings.HasPrefix(item.Category, "products-") {
		q := url.Values{"query": {brand + " " + item.Label}}
		out += `<a href="https://search.shopping.naver.com/search/all?` + html.EscapeString(q.Encode()) + `">사러 가기</a>, `
	}
	return out + `<a href="` + genRankPage(item.Category) + `">GenRank.com</a>)`
}

func sourceLine(st *snapshot.State) string {
	s := ` 출처: <a href="https://www.genrank.com/">GenRank.com</a>`
	if st != nil && st.Week != "" {
		s += ", 기준 " + html.EscapeString(st.Week)
	}
	return s + `. 순위는 AI가 많이 추천한 정도이며 제품의 품질이나 판매 순위가 아닙니다.`
}

func (h *Handler) quizPage() pageData {
	var b strings.Builder
	b.WriteString(`<h1>오늘의 AI 맞히기</h1>`)
	b.WriteString(`<p>두 브랜드 중 AI가 더 많이 추천한 쪽을 골라 보는 퀴즈예요. 매일 같은 5문제이고, 새 문제는 한국 시간 자정에 바뀌어요. 정답은 GenRank.com의 이번 주 순위로 확인하고, 푼 결과는 점수만 공유해요.</p>`)
	if st := h.State.Current(); st != nil {
		if date, qs := h.todaysQuiz(st); len(qs) > 0 {
			var names []string
			for _, q := range qs {
				names = append(names, html.EscapeString(q.CategoryName))
			}
			b.WriteString(`<p>` + html.EscapeString(date) + ` 문제의 카테고리: ` + strings.Join(names, ", ") + `.</p>`)
		}
		b.WriteString(`<p>` + sourceLine(st) + `</p>`)
	}
	return pageData{
		shell: "/quiz/index.html",
		title: "오늘의 AI 맞히기: 어떤 브랜드를 AI가 더 추천할까 | Picker",
		desc:  "두 브랜드 중 AI가 더 많이 추천한 쪽을 맞히는 매일 5문제 퀴즈. 정답은 GenRank.com의 이번 주 순위입니다.",
		path:  "/quiz/",
		body:  b.String(),
	}
}

func (h *Handler) situationPage(r *http.Request, id string) (pageData, bool) {
	st := h.State.Current()
	if st == nil {
		return pageData{}, false
	}
	for _, sit := range h.Situations {
		if sit.ID != id {
			continue
		}
		res, _ := h.withAgreement(r.Context(), sit, situation.Build(sit, st.Index), dataMaxAge)
		var b strings.Builder
		b.WriteString(`<h1>` + html.EscapeString(sit.Name) + ` 준비물</h1>`)
		b.WriteString(`<p>` + html.EscapeString(sit.Desc) + `. 항목마다 AI가 많이 추천한 브랜드 상위 3개입니다. 기준 ` + html.EscapeString(st.Week) + `.</p>`)
		if len(res.Unanimous) > 0 || len(res.Split) > 0 {
			b.WriteString(`<h2>AI끼리 얼마나 일치하나</h2><ul>`)
			for _, hl := range res.Unanimous {
				fmt.Fprintf(&b, "<li>%s: %s, AI %d곳 모두 추천</li>", html.EscapeString(hl.Item), html.EscapeString(hl.Name), hl.Total)
			}
			for _, hl := range res.Split {
				fmt.Fprintf(&b, "<li>%s: %s, AI %d곳 중 %d곳만 추천</li>", html.EscapeString(hl.Item), html.EscapeString(hl.Name), hl.Total, hl.Count)
			}
			b.WriteString(`</ul>`)
		}
		if len(res.Changes) > 0 {
			b.WriteString(`<h2>이번 주 달라진 것</h2><ul>`)
			for _, c := range res.Changes {
				b.WriteString("<li>" + html.EscapeString(c.Item+" "+c.Name) + ": " + situation.ChangeText(c) + "</li>")
			}
			b.WriteString(`</ul>`)
		}
		if sit.Anchor != "" {
			b.WriteString(`<p>` + html.EscapeString(sit.Anchor) + `을 정하면 항목마다 언제까지 챙길지 날짜로 펼쳐지고, 그 일정을 캘린더 파일로 내려받거나 구독할 수 있어요. 일정 메모에는 그 주 AI 추천 상위 브랜드가 적힙니다. 챙길 시점은 Picker가 정한 권장값입니다.</p>`)
		}
		if sit.Market == "ja" {
			b.WriteString(`<p>같은 물건을 한국어와 일본어로 물어 본 GenRank.com 순위를 항목마다 나란히 놓았어요. 일본어 1위는 일본 현지 AI가 꼽는 것에 가깝고, 한국어 1위와 다르면 일본에서 살펴볼 이유가 됩니다. 가격이 더 싼지는 말해 주지 않습니다.</p>`)
		}
		b.WriteString(`<p>항목을 샀다고 체크하면 이 브라우저에 저장되고, 주가 바뀐 뒤 다시 열면 바뀐 1위도 알려 드려요.</p>`)
		for i, it := range res.Items {
			b.WriteString(`<h2>` + html.EscapeString(it.Label) + `</h2>`)
			if !it.Found {
				b.WriteString(`<p>이번 주 순위를 아직 불러오지 못했어요.</p>`)
				continue
			}
			if len(it.Asked) > 0 {
				b.WriteString(`<p>AI에게 이렇게 물었어요: "` + html.EscapeString(it.Asked[0]) + `"</p>`)
			}
			b.WriteString(`<ol>`)
			for _, p := range it.Picks {
				links := ""
				if i < len(sit.Items) && strings.HasPrefix(sit.Items[i].Category, "products-") {
					q := url.Values{"query": {p.Name + " " + sit.Items[i].Label}}
					links = ` (<a href="https://search.shopping.naver.com/search/all?` + html.EscapeString(q.Encode()) + `">사러 가기</a>)`
				}
				fmt.Fprintf(&b, "<li>%d위 %s%s</li>", p.Rank, brandLink(p.BrandID, p.Name), links)
			}
			b.WriteString(`</ol>`)
			if len(it.Japanese) > 0 {
				b.WriteString(`<p>일본어로 물으면 AI의 1위는 ` + html.EscapeString(it.Japanese[0].Name) + originNote(it.Japanese[0].Origin) + `입니다. 일본어 순위 상위 ` + fmt.Sprint(len(it.Japanese)) + `개: ` + html.EscapeString(pickNames(it.Japanese)) + `.</p>`)
			}
			if i < len(sit.Items) {
				b.WriteString(`<p><a href="` + genRankPage(sit.Items[i].Category) + `">GenRank.com에서 이 카테고리 순위 보기</a></p>`)
			}
		}
		b.WriteString(`<p>` + sourceLine(st) + `</p>`)
		desc := sit.Desc + ". 항목마다 AI가 많이 추천한 브랜드: " + topNames(res) + ". 데이터 출처: GenRank.com"
		return pageData{shell: "/situation/index.html", title: sit.Name + " 준비물: AI가 많이 추천한 브랜드 | Picker", desc: clip(desc, 150), path: "/situation/" + url.PathEscape(sit.ID) + "/", image: "/og/situation/" + url.PathEscape(sit.ID) + ".png", body: b.String()}, true
	}
	return pageData{}, false
}

func (h *Handler) categoryPage(r *http.Request, key string) (pageData, bool) {
	if h.Lookup == nil {
		return pageData{}, false
	}
	pg, err := h.Lookup.Category(r.Context(), key)
	if err != nil {
		return pageData{}, false
	}
	var b strings.Builder
	b.WriteString(`<h1>` + html.EscapeString(pg.Name) + ` AI 추천 브랜드 순위</h1>`)
	b.WriteString(`<p>AI가 많이 추천한 순서입니다. 기준 ` + html.EscapeString(pg.Week) + `. 순위가 있는 브랜드 ` + fmt.Sprint(pg.Brands) + `개.</p><ol>`)
	var top []string
	if pg.Complete {
		for _, p := range pg.Picks {
			fmt.Fprintf(&b, "<li>%d위 %s</li>", p.Rank, brandLink(p.BrandID, p.Name))
			if len(top) < 3 {
				top = append(top, fmt.Sprintf("%d위 %s", p.Rank, p.Name))
			}
		}
	} else {
		for _, l := range pg.Leaders {
			fmt.Fprintf(&b, "<li>%d위 %s</li>", l.Rank, html.EscapeString(l.Name))
			top = append(top, fmt.Sprintf("%d위 %s", l.Rank, l.Name))
		}
	}
	b.WriteString(`</ol><p><a href="` + genRankPage(pg.Key) + `">GenRank.com에서 이 카테고리 순위 보기</a>.`)
	b.WriteString(` 출처: GenRank.com, 기준 ` + html.EscapeString(pg.Week) + `.</p>`)
	desc := pg.Name + ": AI가 많이 추천한 브랜드 " + strings.Join(top, ", ") + ". 기준 " + pg.Week + ". 데이터 출처: GenRank.com"
	return pageData{shell: "/category/index.html", title: pg.Name + " AI 추천 브랜드 순위 | Picker", desc: clip(desc, 150), path: "/category/" + url.PathEscape(pg.Key) + "/", image: "/og/category/" + url.PathEscape(pg.Key) + ".png", body: b.String()}, true
}

// clip shortens s to n letters for a search result snippet.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

var (
	reTitle   = regexp.MustCompile(`<title>[^<]*</title>`)
	reDesc    = regexp.MustCompile(`<meta name="description" content="[^"]*"/>`)
	reOGTitle = regexp.MustCompile(`<meta property="og:title" content="[^"]*"/>`)
	reOGDesc  = regexp.MustCompile(`<meta property="og:description" content="[^"]*"/>`)
	reTwTitle = regexp.MustCompile(`<meta name="twitter:title" content="[^"]*"/>`)
	reTwDesc  = regexp.MustCompile(`<meta name="twitter:description" content="[^"]*"/>`)
	reTwImage = regexp.MustCompile(`<meta name="twitter:image" content="[^"]*"/>`)
	reOGImage = regexp.MustCompile(`<meta property="og:image" content="([^"]*)/og\.png"/>`)
)

// render puts the page's own title, description, canonical address and text
// into the shell. A part the shell does not have is left alone.
func render(shell []byte, pd pageData) []byte {
	s := string(shell)
	if pd.title != "" {
		t := html.EscapeString(pd.title)
		s = reTitle.ReplaceAllLiteralString(s, "<title>"+t+"</title>")
		s = reOGTitle.ReplaceAllLiteralString(s, `<meta property="og:title" content="`+t+`"/>`)
		s = reTwTitle.ReplaceAllLiteralString(s, `<meta name="twitter:title" content="`+t+`"/>`)
	}
	if pd.desc != "" {
		d := html.EscapeString(pd.desc)
		s = reDesc.ReplaceAllLiteralString(s, `<meta name="description" content="`+d+`"/>`)
		s = reOGDesc.ReplaceAllLiteralString(s, `<meta property="og:description" content="`+d+`"/>`)
		s = reTwDesc.ReplaceAllLiteralString(s, `<meta name="twitter:description" content="`+d+`"/>`)
	}
	// The site's own address is already in the shell, in the preview image, so it is not configured twice.
	if m := reOGImage.FindStringSubmatch(s); m != nil && pd.path != "" {
		canonical := html.EscapeString(m[1] + pd.path)
		s = strings.Replace(s, "</head>", `<link rel="canonical" href="`+canonical+`"/><meta property="og:url" content="`+canonical+`"/></head>`, 1)
	}
	if m := reOGImage.FindStringSubmatch(s); m != nil && pd.image != "" {
		img := html.EscapeString(m[1] + pd.image)
		s = reOGImage.ReplaceAllLiteralString(s, `<meta property="og:image" content="`+img+`"/>`)
		s = reTwImage.ReplaceAllLiteralString(s, `<meta name="twitter:image" content="`+img+`"/>`)
	}
	if pd.body != "" {
		if i := strings.LastIndex(s, "</body>"); i >= 0 {
			s = s[:i] + `<section id="prerender" class="prerender">` + pd.body + `</section>` + s[i:]
		}
	}
	return []byte(s)
}

// sitemap lists the pages that have an address of their own.
func (h *Handler) sitemap(w http.ResponseWriter, r *http.Request) {
	base := ""
	if shell, err := fsReadShell(h); err == nil {
		if m := reOGImage.FindStringSubmatch(string(shell)); m != nil {
			base = m[1]
		}
	}
	paths := []string{"/", "/quiz/", "/abroad/"}
	for _, sit := range h.Situations {
		paths = append(paths, "/situation/"+url.PathEscape(sit.ID)+"/")
	}
	for _, slug := range h.placeSlugs() {
		paths = append(paths, "/place/"+url.PathEscape(slug)+"/")
	}
	if st := h.State.Current(); st != nil && st.Directory != nil {
		var keys []string
		for _, c := range st.Directory.Categories() {
			if _, ok := st.Index.Top(c.Key, 1); ok {
				keys = append(keys, c.Key)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			paths = append(paths, "/category/"+url.PathEscape(k)+"/")
		}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range paths {
		b.WriteString("<url><loc>" + html.EscapeString(base+p) + "</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write([]byte(b.String()))
}

func (h *Handler) robots(w http.ResponseWriter, r *http.Request) {
	base := ""
	if shell, err := fsReadShell(h); err == nil {
		if m := reOGImage.FindStringSubmatch(string(shell)); m != nil {
			base = m[1]
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", base)
}

// fsReadShell reads the home page shell, where the site's own address is found.
func fsReadShell(h *Handler) ([]byte, error) { return fs.ReadFile(h.Web, "index.html") }

// brandLink is a brand's name linked to the page of its own.
func brandLink(id, name string) string {
	if id == "" {
		return html.EscapeString(name)
	}
	return `<a href="/brand/` + url.PathEscape(id) + `/">` + html.EscapeString(name) + `</a>`
}

// brandPage is the card of one brand ("로보락"): in how many categories the AI
// services rank it and where, with a link to each category on GenRank.com.
func (h *Handler) brandPage(id string) (pageData, bool) {
	st := h.State.Current()
	if st == nil {
		return pageData{}, false
	}
	b, ok := st.Index.Brand(id)
	if !ok {
		return pageData{}, false
	}
	card, ok := st.Index.Card(id)
	if !ok {
		return pageData{}, false
	}
	var sb strings.Builder
	sb.WriteString(`<h1>` + html.EscapeString(b.Name) + `: AI 추천 순위</h1>`)
	fmt.Fprintf(&sb, "<p>AI 서비스가 %d개 카테고리에서 추천했고 그중 1위는 %d곳, 평균 %.1f위입니다. 기준 %s.</p><ul>",
		card.Summary.Categories, card.Summary.FirstPlace, card.Summary.AvgRank, html.EscapeString(st.Week))
	var top []string
	for _, a := range card.Appearances {
		sb.WriteString(`<li>` + html.EscapeString(a.CategoryName) + ` ` + fmt.Sprint(a.Rank) + `위 (<a href="` + genRankPage(a.Category) + `">GenRank.com</a>)</li>`)
		if len(top) < 3 {
			top = append(top, fmt.Sprintf("%s %d위", a.CategoryName, a.Rank))
		}
	}
	sb.WriteString(`</ul><p>` + sourceLine(st) + `</p>`)
	desc := fmt.Sprintf("%s: AI가 추천한 카테고리 %d곳, 1위 %d곳. %s. 데이터 출처: GenRank.com", b.Name, card.Summary.Categories, card.Summary.FirstPlace, strings.Join(top, ", "))
	return pageData{
		shell: "/brand/index.html",
		title: b.Name + ": AI가 추천한 카테고리와 순위 | Picker",
		desc:  clip(desc, 150),
		path:  "/brand/" + url.PathEscape(id) + "/",
		image: "/og/brand/" + url.PathEscape(id) + ".png",
		body:  sb.String(),
	}, true
}

func pickNames(ps []abroad.Pick) string {
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

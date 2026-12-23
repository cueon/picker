package api

import (
	"image/png"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"picker/domain/situation"
)

const shellHTML = `<!DOCTYPE html><html><head><title>Picker: 뭐 사지? AI한테 물어봐요</title>` +
	`<meta name="twitter:image" content="https://example.test/og.png"/>` +
	`<meta name="description" content="기본 설명"/>` +
	`<meta property="og:title" content="Picker: 뭐 사지? AI한테 물어봐요"/>` +
	`<meta property="og:description" content="기본 설명"/>` +
	`<meta property="og:image" content="https://example.test/og.png"/>` +
	`<meta name="twitter:title" content="Picker: 뭐 사지? AI한테 물어봐요"/>` +
	`<meta name="twitter:description" content="기본 설명"/></head><body><main></main></body></html>`

func pagesServer() http.Handler {
	web := fstest.MapFS{
		"index.html":           {Data: []byte(shellHTML)},
		"situation/index.html": {Data: []byte(shellHTML)},
		"category/index.html":  {Data: []byte(shellHTML)},
		"quiz/index.html":      {Data: []byte(shellHTML)},
		"brand/index.html":     {Data: []byte(shellHTML)},
	}
	f := &fakeLookup{asked: map[string][]string{"movie": {"요즘 볼 만한 영화 앱 추천해 줘"}}}
	return (&Handler{State: fixedState{testState()}, Lookup: f, Web: web, Situations: []situation.Situation{{
		ID: "move", Name: "자취 시작", Desc: "처음 혼자 살 때 챙길 것",
		Items: []situation.SituationItem{{Label: "영상", Category: "movie"}},
	}}}).Routes()
}

func TestHomeHTMLAlreadyHoldsTheSituationsAndTheSource(t *testing.T) {
	rec := get(t, pagesServer(), "/")
	body := rec.Body.String()
	for _, want := range []string{`id="prerender"`, `href="/situation/move/"`, "자취 시작", "영상 AI 1위: 넷플릭스", "https://www.genrank.com/en-us/c/movie", "이 브라우저에 저장", "캘린더 파일로 내려받거나 구독", "Picker가 정한 권장값", "같은 물건, 언어만 바꿨더니 AI의 1위가 달라졌어요", "이 차이를 쓰는 곳", `rel="canonical" href="https://example.test/"`} {
		if !strings.Contains(body, want) {
			t.Errorf("home HTML lacks %q", want)
		}
	}
}

func TestASituationHasItsOwnAddressTitleAndText(t *testing.T) {
	rec := get(t, pagesServer(), "/situation/move/")
	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	for _, want := range []string{
		"<title>자취 시작 준비물", `og:title" content="자취 시작 준비물`, "<h1>자취 시작 준비물</h1>", "1위 <a href=\"/brand/", ">넷플릭스</a>", `AI에게 이렇게 물었어요: "요즘 볼 만한 영화 앱 추천해 줘"`,
		`https://www.genrank.com/en-us/c/movie`, `rel="canonical" href="https://example.test/situation/move/"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("situation HTML lacks %q", want)
		}
	}
	if strings.Contains(body, "기본 설명") {
		t.Errorf("the default description must be replaced")
	}
	if rec := get(t, pagesServer(), "/situation/nope/"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown situation = %d, want 404", rec.Code)
	}
}

func TestAddressWithoutSlashRedirectsAndKeepsTheQuery(t *testing.T) {
	rec := get(t, pagesServer(), "/situation/move?x=1")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/situation/move/?x=1" {
		t.Fatalf("code=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestTheOldQueryAddressesStillOpenTheShell(t *testing.T) {
	rec := get(t, pagesServer(), "/situation/?id=move")
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "prerender") {
		t.Fatalf("the shell is served as it is: %d", rec.Code)
	}
}

func TestSitemapAndRobots(t *testing.T) {
	h := pagesServer()
	sm := get(t, h, "/sitemap.xml").Body.String()
	for _, want := range []string{"<loc>https://example.test/</loc>", "<loc>https://example.test/situation/move/</loc>"} {
		if !strings.Contains(sm, want) {
			t.Errorf("sitemap lacks %q: %s", want, sm)
		}
	}
	if rb := get(t, h, "/robots.txt").Body.String(); !strings.Contains(rb, "Sitemap: https://example.test/sitemap.xml") {
		t.Errorf("robots = %q", rb)
	}
}

func TestItemLinksOfferAShopOnlyForThingsSoldInShops(t *testing.T) {
	shop := itemLinks(situation.SituationItem{Label: "노트북", Category: "products-electronics-computers"}, "LG 그램")
	if !strings.Contains(shop, "search.shopping.naver.com") || !strings.Contains(shop, "genrank.com/en-us/c/products-electronics-computers") {
		t.Errorf("a product gets both links: %s", shop)
	}
	svc := itemLinks(situation.SituationItem{Label: "영상", Category: "services-streaming"}, "넷플릭스")
	if strings.Contains(svc, "search.shopping") || !strings.Contains(svc, "genrank.com") {
		t.Errorf("a service has no shop link: %s", svc)
	}
}

func TestQuizPageHasItsOwnTitleTextAndIsInTheSitemap(t *testing.T) {
	h := pagesServer()
	body := get(t, h, "/quiz/").Body.String()
	for _, want := range []string{"<title>오늘의 AI 맞히기", "<h1>오늘의 AI 맞히기</h1>", `rel="canonical" href="https://example.test/quiz/"`, "GenRank.com"} {
		if !strings.Contains(body, want) {
			t.Errorf("quiz HTML lacks %q", want)
		}
	}
	if sm := get(t, h, "/sitemap.xml").Body.String(); !strings.Contains(sm, "<loc>https://example.test/quiz/</loc>") {
		t.Errorf("sitemap lacks the quiz: %s", sm)
	}
}

func TestAbroadPageCarriesItsOwnFirstHTML(t *testing.T) {
	h := abroadServer(fakeAbroad{
		"phone": jpEntry("2026-11-29", "パナソニック", "Apple"),
		"ott":   jpEntry("2026-11-29", "Netflix"),
	})
	rec := get(t, h, "/abroad/")
	body := rec.Body.String()
	for _, want := range []string{"<title>AI도 자국 브랜드를 밀까요", "일본어로 물으면 1위가 일본 브랜드인 카테고리는 2개 중 1개", "표에 없는 브랜드는 세지 않았습니다", "측정 주와 집계 방법이 달라서", "출처: GenRank.com"} {
		if !strings.Contains(body, want) {
			t.Errorf("first HTML is missing %q", want)
		}
	}
}

func TestBrandHasAnAddressOfItsOwnAndSituationsLinkToIt(t *testing.T) {
	h := pagesServer()
	home := get(t, h, "/situation/move/").Body.String()
	var path string
	if i := strings.Index(home, `href="/brand/`); i >= 0 {
		rest := home[i+len(`href="`):]
		path = rest[:strings.Index(rest, `"`)]
	}
	if path == "" {
		t.Fatalf("the situation page does not link to a brand page:\n%s", home)
	}
	rec := get(t, h, path)
	body := rec.Body.String()
	for _, want := range []string{"<title>", ": AI가 추천한 카테고리와 순위 | Picker", "GenRank.com", "출처"} {
		if !strings.Contains(body, want) {
			t.Errorf("brand page is missing %q:\n%s", want, body)
		}
	}
	if rec := get(t, h, "/brand/없는브랜드/"); rec.Code != 404 {
		t.Errorf("unknown brand = %d, want 404", rec.Code)
	}
	if rec := get(t, h, "/brand/x"); rec.Code != 301 {
		t.Errorf("slash-less = %d, want 301", rec.Code)
	}
}

func TestEachPageNamesItsOwnPreviewPicture(t *testing.T) {
	h := pagesServer()
	body := get(t, h, "/situation/move/").Body.String()
	if !strings.Contains(body, `og:image" content="https://example.test/og/situation/move.png"`) || !strings.Contains(body, `twitter:image" content="https://example.test/og/situation/move.png"`) {
		t.Errorf("situation page keeps the shared picture:\n%s", body[:600])
	}
	home := get(t, h, "/").Body.String()
	if !strings.Contains(home, `og:image" content="https://example.test/og.png"`) {
		t.Error("the home page lost the shared picture")
	}
}

func TestPreviewPicturesAreRealPNGsOfTheRightSize(t *testing.T) {
	h := pagesServer()
	for _, path := range []string{"/og/situation/move.png", "/og/category/movie.png"} {
		rec := get(t, h, path)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%s = %d %s", path, rec.Code, rec.Header().Get("Content-Type"))
		}
		cfg, err := png.DecodeConfig(rec.Body)
		if err != nil || cfg.Width != 1200 || cfg.Height != 630 {
			t.Errorf("%s: %v %+v", path, err, cfg)
		}
	}
	for _, path := range []string{"/og/situation/none.png", "/og/unknown/x.png"} {
		if rec := get(t, h, path); rec.Code != 404 {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
}

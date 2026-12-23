package api

import (
	"strings"
	"testing"
	"testing/fstest"

	"picker/application/placesync"
	"picker/domain/place"
)

type fakePlaces map[string]placesync.Entry

func (f fakePlaces) All() map[string]placesync.Entry { return f }

func board(question string, names ...string) placesync.Entry {
	b := place.Board{Slug: "x", Question: question, Week: "2026-12-20", From: "2026-11-29", To: "2026-12-20", Asked: 6}
	for i, n := range names {
		b.Venues = append(b.Venues, place.Venue{Name: n, Now: 4 - i, Mentions: 16 - i, Trials: 26, MeanRank: 2})
	}
	return placesync.Entry{Board: b}
}

func placesServer(p fakePlaces) *Handler {
	return &Handler{
		State: fixedState{testState()},
		Web: fstest.MapFS{
			"index.html":       {Data: []byte(shellHTML)},
			"place/index.html": {Data: []byte(shellHTML)},
		},
		Places: p,
		Regions: []place.Region{
			{Slug: "seoul-seocho", Name: "서울 서초구", Lat: 37.48, Lon: 127.03},
			{Slug: "busan", Name: "부산", Lat: 35.18, Lon: 129.07},
			{Slug: "jeju", Name: "제주", Lat: 33.5, Lon: 126.53},
		},
	}
}

func TestPlacesListsOnlyRegionsThatHaveABoard(t *testing.T) {
	h := placesServer(fakePlaces{
		placesync.Key("seoul-seocho", "places-cafes"):     board("서초 카페 추천해 줘", "이로"),
		placesync.Key("seoul-seocho", "places-campsites"): board("서초 캠핑장", "캠핑"),
		placesync.Key("busan", "places-cafes"):            {Board: place.Board{Venues: []place.Venue{}}}, // nothing named
	}).Routes()
	_, out := do(t, h, "GET", "/api/places", "")
	regs := out["regions"].([]any)
	if out["ready"] != true || len(regs) != 1 {
		t.Fatalf("out = %v, want only the region with places", out)
	}
	first := regs[0].(map[string]any)
	kinds := first["kinds"].([]any)
	if first["slug"] != "seoul-seocho" || first["lat"].(float64) != 37.48 || len(kinds) != 2 || kinds[0] != "places-cafes" {
		t.Fatalf("region = %v", first)
	}
}

func TestPlacesOfARegionComeInTheOrderOfTheKinds(t *testing.T) {
	h := placesServer(fakePlaces{
		placesync.Key("seoul-seocho", "places-campsites"): board("q2", "캠핑"),
		placesync.Key("seoul-seocho", "places-cafes"):     board("q1", "이로", "태양"),
	}).Routes()
	rec, out := do(t, h, "GET", "/api/places/seoul-seocho", "")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	boards := out["boards"].([]any)
	k0 := boards[0].(map[string]any)["kind"].(map[string]any)
	k1 := boards[1].(map[string]any)["kind"].(map[string]any)
	if len(boards) != 2 || k0["key"] != "places-cafes" || k0["indoor"] != true || k1["key"] != "places-campsites" || k1["indoor"] != false {
		t.Fatalf("boards = %v", boards)
	}
}

func TestPlacesOfAnUnknownOrEmptyRegionIs404(t *testing.T) {
	h := placesServer(fakePlaces{placesync.Key("seoul-seocho", "places-cafes"): board("q", "이로")}).Routes()
	for _, path := range []string{"/api/places/nowhere", "/api/places/jeju"} {
		if rec, _ := do(t, h, "GET", path, ""); rec.Code != 404 {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
}

func TestARegionPageHasItsOwnTextTitleAndPicture(t *testing.T) {
	h := placesServer(fakePlaces{
		placesync.Key("seoul-seocho", "places-cafes"): board("서초 카페 추천해 줘", "이로 (EERO)", "태양커피"),
	}).Routes()
	body := get(t, h, "/place/seoul-seocho/").Body.String()
	for _, want := range []string{
		"<title>서울 서초구 카페 AI 추천 | Picker", "<h1>서울 서초구 카페 AI 추천</h1>", `AI에게 이렇게 물었어요: "서초 카페 추천해 줘"`,
		"이로 (EERO): 이번 주 AI 6곳 중 4곳이 꼽았어요, 최근 4주 26번 중 16번 언급", "https://map.naver.com/p/search/", "GenRank.com에서 이 카테고리 보기",
		`og:image" content="https://example.test/og/place/seoul-seocho.png`, "Picker가 정했습니다",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("region page lacks %q", want)
		}
	}
	if rec := get(t, h, "/place/seoul-seocho"); rec.Code != 301 && rec.Code != 302 && rec.Code != 307 && rec.Code != 308 {
		t.Errorf("a missing slash must redirect, got %d", rec.Code)
	}
	if rec := get(t, h, "/place/jeju/"); rec.Code == 200 && strings.Contains(rec.Body.String(), "id=\"prerender\"") {
		t.Errorf("a region without places must not get its own text")
	}
}

func TestRegionsWithPlacesAreInTheSitemapAndHaveAPreviewPicture(t *testing.T) {
	h := placesServer(fakePlaces{placesync.Key("seoul-seocho", "places-cafes"): board("q", "이로")}).Routes()
	if sm := get(t, h, "/sitemap.xml").Body.String(); !strings.Contains(sm, "/place/seoul-seocho/") || strings.Contains(sm, "/place/jeju/") {
		t.Errorf("sitemap = %s", sm)
	}
	rec := get(t, h, "/og/place/seoul-seocho.png")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("og = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if get(t, h, "/og/place/jeju.png").Code != 404 {
		t.Error("a region without places has no picture")
	}
}

func TestWithoutPlacesTheRoutesStillAnswer(t *testing.T) {
	h := (&Handler{State: fixedState{testState()}}).Routes()
	if rec, out := do(t, h, "GET", "/api/places", ""); rec.Code != 200 || out["ready"] != false {
		t.Fatalf("status %d out %v", rec.Code, out)
	}
}

func TestHomeFirstHTMLSaysWhatItDoesAndLinksTheRegions(t *testing.T) {
	h := placesServer(fakePlaces{
		placesync.Key("seoul-seocho", "places-cafes"):     board("q", "이로 (EERO)"),
		placesync.Key("seoul-seocho", "places-campsites"): board("q", "캠핑 하나"),
		placesync.Key("jeju", "places-cafes"):             {Board: place.Board{Venues: []place.Venue{}}},
	})
	h.Situations = nil
	body := get(t, h.Routes(), "/").Body.String()
	for _, want := range []string{
		"오늘 어디 가지? 날씨 보고 AI가 꼽은 동네 장소", "실내인 곳을, 날씨가 좋으면 야외인 곳을 먼저", "Picker가 정했습니다", "서버로 보내지 않습니다",
		`<a href="/place/seoul-seocho/">서울 서초구</a>: 카페 이로 (EERO), 캠핑장 캠핑 하나`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("home first HTML lacks %q", want)
		}
	}
	if strings.Contains(body, "/place/jeju/") {
		t.Errorf("a region without places must not be linked")
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"picker/application/abroadsync"
	"picker/domain/abroad"
	"picker/domain/ranking"
	"picker/domain/situation"
)

type fakeAbroad map[string]abroadsync.Entry

func (f fakeAbroad) All() map[string]abroadsync.Entry { return f }

func abroadServer(jp fakeAbroad) http.Handler {
	h := &Handler{
		State: fixedState{testState()},
		Web: fstest.MapFS{
			"index.html":        {Data: []byte(shellHTML)},
			"abroad/index.html": {Data: []byte(shellHTML)},
		},
		Situations: []situation.Situation{{ID: "s", Name: "S", Items: []situation.SituationItem{
			{Label: "영상 스트리밍", Category: "ott"},
			{Label: "스마트폰", Category: "phone"},
			{Label: "영화", Category: "movie"},
		}}},
		Abroad:  jp,
		Origins: abroad.NewOrigins(map[string][]string{"KR": {"삼성"}, "JP": {"パナソニック"}, "ETC": {"Apple", "넷플릭스", "Netflix"}}),
	}
	return h.Routes()
}

func jpEntry(week string, names ...string) abroadsync.Entry {
	var es []ranking.Entry
	for i, n := range names {
		es = append(es, ranking.Entry{Rank: i + 1, Name: n})
	}
	return abroadsync.Entry{Category: ranking.Category{WeekStart: week, Entries: es}}
}

func TestAbroadLinesUpBothMarketsAndCountsHomeBrands(t *testing.T) {
	h := abroadServer(fakeAbroad{
		"phone": jpEntry("2026-11-29", "パナソニック", "Apple"),
		"ott":   jpEntry("2026-11-29", "Netflix"),
	})
	rec, out := do(t, h, "GET", "/api/abroad", "")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	rows := out["rows"].([]any)
	if len(rows) != 2 { // movie has no Japanese answer yet
		t.Fatalf("rows = %d, want the two categories that have both answers", len(rows))
	}
	sum := out["summary"].(map[string]any)
	kr := sum["kr"].(map[string]any)
	jp := sum["jp"].(map[string]any)
	// phone: KR first is 삼성 (home), JP first is パナソニック (home). ott: both Netflix (abroad for both).
	if kr["home"].(float64) != 1 || kr["classified"].(float64) != 2 || jp["home"].(float64) != 1 || jp["classified"].(float64) != 2 {
		t.Fatalf("summary = %v", sum)
	}
	if out["krWeek"] != "2026-W51" || out["jpWeeks"].([]any)[0] != "2026-11-29" {
		t.Fatalf("weeks = %v %v", out["krWeek"], out["jpWeeks"])
	}
}

func TestAbroadIsEmptyUntilJapaneseAnswersAreStored(t *testing.T) {
	_, out := do(t, abroadServer(fakeAbroad{}), "GET", "/api/abroad", "")
	if out["ready"] != false || len(out["rows"].([]any)) != 0 {
		t.Fatalf("out = %v", out)
	}
}

func TestAbroadWithoutTheFeatureStillAnswers(t *testing.T) {
	h := (&Handler{State: fixedState{testState()}}).Routes()
	rec, _ := do(t, h, "GET", "/api/abroad", "")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var _ = json.Marshal
}

func TestHomeFirstHTMLLeadsWithTheFinding(t *testing.T) {
	h := abroadServer(fakeAbroad{"phone": jpEntry("2026-11-29", "パナソニック"), "ott": jpEntry("2026-11-29", "Netflix")})
	body := get(t, h, "/").Body.String()
	for _, want := range []string{`href="/abroad/"`, "AI는 묻는 언어의 나라 브랜드를 많이 꼽아요", "일본어로 물으면 1위가 일본 브랜드인 카테고리는 2개 중 1개", "스마트폰: 한국어 1위", "(한국 브랜드), 일본어 1위 パナソニック(일본 브랜드)"} {
		if !strings.Contains(body, want) {
			t.Errorf("home first HTML lacks %q", want)
		}
	}
}

func tripServer(jp fakeAbroad) http.Handler {
	h := &Handler{
		State: fixedState{testState()},
		Web: fstest.MapFS{
			"index.html":           {Data: []byte(shellHTML)},
			"situation/index.html": {Data: []byte(shellHTML)},
		},
		Situations: []situation.Situation{{ID: "trip", Name: "여행 쇼핑", Desc: "가서 살 것", Market: "ja", Items: []situation.SituationItem{
			{Label: "스마트폰", Category: "phone"},
			{Label: "영화", Category: "movie"},
		}}},
		Abroad:  jp,
		Origins: abroad.NewOrigins(map[string][]string{"KR": {"삼성"}, "JP": {"パナソニック"}}),
	}
	return h.Routes()
}

func TestAJapanMarketSituationCarriesTheJapaneseFirstPlaces(t *testing.T) {
	h := tripServer(fakeAbroad{"phone": jpEntry("2026-11-29", "パナソニック", "Apple")})
	rec, out := do(t, h, "GET", "/api/situations/trip", "")
	if rec.Code != 200 || out["market"] != "ja" {
		t.Fatalf("status %d market %v", rec.Code, out["market"])
	}
	items := out["items"].([]any)
	phone := items[0].(map[string]any)
	jp := phone["japanese"].([]any)
	first := jp[0].(map[string]any)
	if len(jp) != 2 || first["name"] != "パナソニック" || first["origin"] != "JP" || phone["japaneseWeek"] != "2026-11-29" {
		t.Fatalf("phone = %v", phone)
	}
	if _, has := items[1].(map[string]any)["japanese"]; has {
		t.Errorf("an item without a stored Japanese answer must not carry one")
	}
}

func TestAJapanMarketSituationSaysItInTheFirstHTML(t *testing.T) {
	h := tripServer(fakeAbroad{"phone": jpEntry("2026-11-29", "パナソニック", "Apple")})
	body := get(t, h, "/situation/trip/").Body.String()
	for _, want := range []string{"한국어와 일본어로 물어", "일본어로 물으면 AI의 1위는 パナソニック(일본 브랜드)", "가격이 더 싼지는 말해 주지 않습니다"} {
		if !strings.Contains(body, want) {
			t.Errorf("first HTML lacks %q", want)
		}
	}
}

func TestASituationWithoutAMarketIgnoresTheJapaneseAnswers(t *testing.T) {
	h := abroadServer(fakeAbroad{"phone": jpEntry("2026-11-29", "パナソニック")})
	_, out := do(t, h, "GET", "/api/situations/s", "")
	for _, it := range out["items"].([]any) {
		if _, has := it.(map[string]any)["japanese"]; has {
			t.Fatalf("item = %v", it)
		}
	}
}

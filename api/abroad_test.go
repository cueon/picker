package api

import (
	"encoding/json"
	"net/http"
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

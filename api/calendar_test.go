package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"picker/domain/situation"
)

func calendarServer() http.Handler {
	h := &Handler{
		State: fixedState{testState()},
		Now:   func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, kst) },
		Situations: []situation.Situation{
			{ID: "move", Name: "자취 시작", Anchor: "입주일", Items: []situation.SituationItem{
				{Label: "소형 가전(전자레인지, 밥솥)", Category: "oven", Lead: 14},
				{Label: "영상 스트리밍", Category: "ott", Service: true},
			}},
			{ID: "plain", Name: "날짜 없음", Items: []situation.SituationItem{{Label: "x", Category: "ott"}}},
		},
	}
	return h.Routes()
}

func fetch(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.Host = "example.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCalendarPlacesEachItemBeforeTheDay(t *testing.T) {
	rec := fetch(calendarServer(), "/api/situations/move/calendar.ics?date=2027-03-02")
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
		t.Errorf("content type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "END:VCALENDAR\r\n",
		"DTSTART;VALUE=DATE:20270216", // 입주일 14일 전
		"DTSTART;VALUE=DATE:20270302", // 스트리밍(0일 전)과 입주일 자체
		"SUMMARY:소형 가전(전자레인지\\, 밥솥) 챙기기 (입주일 14일 전)",
		"SUMMARY:영상 스트리밍 챙기기 (입주일 당일)",
		"SUMMARY:입주일: 자취 시작",
		"UID:move-ott-20270302@picker",
		"URL:https://example.test/situation/move/",
		"TRIGGER:PT9H",
	} {
		if !strings.Contains(unfold(body), want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	// Every ranking sentence names its source and what the ranking is not.
	if !strings.Contains(unfold(body), "출처: GenRank.com") || !strings.Contains(unfold(body), escapeText("AI 추천 1위 넷플릭스, 2위 TVING, 3위 쿠팡플레이")) {
		t.Errorf("notes are missing the picks or the source:\n%s", body)
	}
}

func unfold(s string) string { return strings.ReplaceAll(s, "\r\n ", "") }

func TestCalendarLinesAreFoldedWithoutBreakingCharacters(t *testing.T) {
	body := fetch(calendarServer(), "/api/situations/move/calendar.ics?date=2027-03-02").Body.String()
	for _, line := range strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d bytes: %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("broken character in %q", line)
		}
	}
	if strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Error("a bare newline is in the file")
	}
}

func TestCalendarRefusesWhatItCannotMake(t *testing.T) {
	h := calendarServer()
	for path, want := range map[string]int{
		"/api/situations/move/calendar.ics":                  http.StatusBadRequest, // no date
		"/api/situations/move/calendar.ics?date=내일":          http.StatusBadRequest,
		"/api/situations/move/calendar.ics?date=2026-01-01":  http.StatusBadRequest, // more than a month ago
		"/api/situations/move/calendar.ics?date=2031-01-01":  http.StatusBadRequest, // beyond two years
		"/api/situations/plain/calendar.ics?date=2027-03-02": http.StatusNotFound,   // no anchor day
		"/api/situations/none/calendar.ics?date=2027-03-02":  http.StatusNotFound,
	} {
		if rec := fetch(h, path); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestEscapeTextAndFold(t *testing.T) {
	if got := escapeText("a,b;c\\d\ne"); got != `a\,b\;c\\d\ne` {
		t.Errorf("escapeText = %q", got)
	}
	long := "DESCRIPTION:" + strings.Repeat("가", 60)
	folded := fold(long)
	if unfold(folded) != long {
		t.Error("folding lost text")
	}
	for _, l := range strings.Split(folded, "\r\n") {
		if len(l) > 75 {
			t.Errorf("piece of %d bytes", len(l))
		}
	}
}

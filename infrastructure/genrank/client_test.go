package genrank

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"picker/domain/ranking"
)

func TestRankingsSendsKeyAndParses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" || r.URL.Path != "/api/v2/categories/ott/rankings" || r.URL.Query().Get("language") != "ko" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"meta":{},"category":{"key":"ott","name_ko":"영상 스트리밍 앱"},"week_start":"2026-12-20","previous_week":"2026-12-13","rankings":[{"id":"x","slug":"netflix","name":"넷플릭스","rank":1,"score":9.5,"previous_rank":2}]}`))
	}))
	defer srv.Close()

	got, raw, err := NewClient(srv.URL, "k").Rankings(context.Background(), "ott")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "영상 스트리밍 앱" || len(got.Entries) != 1 || got.Entries[0].Name != "넷플릭스" || got.WeekStart != "2026-12-20" || got.Entries[0].PreviousRank == nil || *got.Entries[0].PreviousRank != 2 || len(raw) == 0 {
		t.Fatalf("got %+v raw=%s", got, raw)
	}
}

func TestQuotaAndMinuteLimitsAreTold(t *testing.T) {
	code := "RATE_LIMITED"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "23")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":"x","code":"` + code + `"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "k")

	_, _, err := c.Rankings(context.Background(), "x")
	var limit *ranking.LimitError
	if !errors.As(err, &limit) || limit.Quota || limit.RetryAfter != 23*time.Second || !errors.Is(err, ranking.ErrRateLimited) {
		t.Fatalf("minute limit: got %v", err)
	}
	code = "QUOTA_EXCEEDED"
	_, _, err = c.Rankings(context.Background(), "x")
	if !errors.As(err, &limit) || !limit.Quota || !errors.Is(err, ranking.ErrQuotaExceeded) || errors.Is(err, ranking.ErrRateLimited) {
		t.Fatalf("quota: got %v", err)
	}
}

func TestRateLimitedAndServerErrors(t *testing.T) {
	status := http.StatusTooManyRequests
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	c := NewClient(srv.URL, "k")

	if _, _, err := c.Rankings(context.Background(), "x"); !errors.Is(err, ranking.ErrRateLimited) {
		t.Fatalf("429 must map to ranking.ErrRateLimited, got %v", err)
	}
	status = http.StatusInternalServerError
	if _, _, err := c.Rankings(context.Background(), "x"); err == nil || errors.Is(err, ranking.ErrRateLimited) {
		t.Fatalf("500 must be a plain error, got %v", err)
	}
}

const categoriesBody = `{"meta":{"api_version":"v2"},"total":3,"categories":[
  {"key":"products","name_ko":"제품","level":1,"parent_key":null,"brands":9000,"leaders":[]},
  {"key":"products-home-vacuums","name_ko":"청소기 및 로봇청소기","level":3,"parent_key":"products-home","brands":427,
   "leaders":[{"id":"a","slug":"dyson","name":"Dyson","score":98.5},{"id":"b","slug":"lg","name":"LG전자","score":90.1}],
   "match":{"kind":"name","score":0.8}}]}`

func TestParseCategories(t *testing.T) {
	got, err := ParseCategories([]byte(categoriesBody))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err=%v", got, err)
	}
	if got[0].Key != "products" || got[0].Parent != "" || got[0].Level != 1 {
		t.Fatalf("root = %+v", got[0])
	}
	v := got[1]
	if v.Key != "products-home-vacuums" || v.Name != "청소기 및 로봇청소기" || v.Parent != "products-home" || v.Brands != 427 {
		t.Fatalf("category = %+v", v)
	}
	if len(v.Leaders) != 2 || v.Leaders[0].Name != "Dyson" || v.Leaders[0].Score != 98.5 {
		t.Fatalf("leaders = %+v", v.Leaders)
	}
	if _, err := ParseCategories([]byte("not json")); err == nil {
		t.Fatal("broken JSON must be an error")
	}
}

func TestSearchCategoriesSendsTheQueryEncoded(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Write([]byte(categoriesBody))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, "k").SearchCategories(context.Background(), "냉장고 & 세탁기")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err=%v", got, err)
	}
	if want := "language=ko&limit=6&q=%EB%83%89%EC%9E%A5%EA%B3%A0+%26+%EC%84%B8%ED%83%81%EA%B8%B0"; query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
}

func TestMatrixAsksForTheKoreanIndexAndParses(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		w.Write([]byte(`{"surfaces":[{"model_id":"openai/gpt-6-luna","name":"GPT","role":"scored","weight":25}],
		  "rows":[{"id":"a","name":"LG전자","cells":[{"model_id":"openai/gpt-6-luna","trials":32,"mentions":4}]}]}`))
	}))
	defer srv.Close()

	m, raw, err := NewClient(srv.URL, "k").Matrix(context.Background(), "major")
	if err != nil || len(raw) == 0 {
		t.Fatalf("err=%v raw=%d", err, len(raw))
	}
	if path != "/api/v2/categories/major/matrix" || query != "language=ko&limit=30" {
		t.Fatalf("path=%q query=%q", path, query)
	}
	if a, ok := m.For("LG전자"); !ok || a.Count != 1 || a.Cells[0].Trials != 32 {
		t.Fatalf("agreement = %+v ok=%v", a, ok)
	}
	if _, err := ParseMatrix([]byte("not json")); err == nil {
		t.Fatal("broken JSON must be an error")
	}
}

func TestQuestionsAsksForTheCategoryAndKeepsTheText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" || r.URL.Path != "/api/v2/categories/products-baby-strollers/questions" || r.URL.Query().Get("language") != "ko" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"meta":{},"category":{"key":"products-baby-strollers"},"total":3,"questions":[
			{"slug":"a","text":"쌍둥이 유모차 추천해 줘","intent":"best"},
			{"slug":"b","text":"  여행용으로 좋은 경량 유모차는?  ","intent":null},
			{"slug":"c","text":"   "}]}`))
	}))
	defer srv.Close()

	got, err := NewClient(srv.URL, "k").Questions(context.Background(), "products-baby-strollers")
	if err != nil || len(got) != 2 || got[0] != "쌍둥이 유모차 추천해 줘" || got[1] != "여행용으로 좋은 경량 유모차는?" {
		t.Fatalf("got %q err=%v; the text is trimmed and an empty one is dropped", got, err)
	}
}

func TestParseQuestionsRejectsBrokenJSON(t *testing.T) {
	if _, err := ParseQuestions([]byte("{")); err == nil {
		t.Fatal("broken JSON must be an error")
	}
}

func TestParsePlaceKeepsTheVenuesTheAIServicesNamed(t *testing.T) {
	body, err := os.ReadFile("testdata/place_result.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParsePlace(body, 5)
	if err != nil {
		t.Fatal(err)
	}
	if b.Slug != "places-cafes--seoul-seocho" || b.Question != "서초 카페 추천해 줘" || b.Week != "2026-12-20" || b.Asked != 6 {
		t.Fatalf("board = %+v", b)
	}
	if len(b.Venues) == 0 || b.Venues[0].Name != "이로 (EERO)" || b.Venues[0].Now < 3 || b.Venues[0].Mentions == 0 {
		t.Fatalf("venues = %+v", b.Venues)
	}
}

func TestParsePlaceRefusesAnEmptyResult(t *testing.T) {
	if _, err := ParsePlace([]byte(`{"results":[]}`), 5); err == nil {
		t.Fatal("want an error when the question has no result")
	}
}

func TestParsePublishedKeepsOnlyTheKindsTheSiteShows(t *testing.T) {
	got, err := ParsePublished([]byte(`{"regions":[{"slug":"busan","leaves":[{"key":"places-cafes","published":true},{"key":"places-dining","published":false}]},{"slug":"seoul","leaves":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got["busan"]) != 1 || got["busan"][0] != "places-cafes" || len(got["seoul"]) != 0 {
		t.Fatalf("got = %v", got)
	}
}

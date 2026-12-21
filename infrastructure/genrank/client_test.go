package genrank

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"picklist/domain/ranking"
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

func TestParseCategoriesShapes(t *testing.T) {
	cases := map[string]string{
		"배열":         `[{"slug":"a","name":"A"},{"slug":"b"}]`,
		"categories": `{"categories":[{"slug":"a","name":"A"},{"slug":"b"}]}`,
		"v2 key":     `{"meta":{"total":2},"categories":[{"key":"a","name_ko":"A"},{"key":"b"}]}`,
		"data와 id":   `{"data":[{"id":"a"},{"id":"b"}]}`,
		"중복 제거":      `[{"slug":"a"},{"slug":"a"},{"slug":"b"}]`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ParseCategories([]byte(body))
			if err != nil || len(got) != 2 || got[0].Slug != "a" || got[1].Slug != "b" {
				t.Fatalf("got %+v err=%v", got, err)
			}
		})
	}
	for _, bad := range []string{`{}`, `[]`, `not json`, `[1,2]`} {
		if _, err := ParseCategories([]byte(bad)); err == nil {
			t.Fatalf("%q must be rejected", bad)
		}
	}
}

func TestCategoriesFallsBackToSecondPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`[{"slug":"a"}]`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, "k").Categories(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v err=%v", got, err)
	}
}

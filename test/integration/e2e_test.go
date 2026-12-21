// Package integration runs the whole pipeline against a real PostgreSQL and a
// fake GenRank server: fetch, store, index, serve. It needs TEST_DATABASE_URL.
package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"picklist/api"
	"picklist/application/collector"
	"picklist/application/snapshot"
	"picklist/domain/match"
	"picklist/domain/situation"
	"picklist/infrastructure/genrank"
	"picklist/infrastructure/store"
	"picklist/test/testdb"
)

// fakeGenRank serves a category list and one ranking per category, and counts
// ranking calls so tests can tell whether anything was fetched.
type fakeGenRank struct {
	srv      *httptest.Server
	rankings atomic.Int32
	down     atomic.Bool
}

func newFakeGenRank(t *testing.T, key string) *fakeGenRank {
	f := &fakeGenRank{}
	data := map[string]string{
		"ott":   `{"category":{"key":"ott","name_ko":"영상 스트리밍 앱"},"week_start":"2026-12-13","rankings":[{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"},{"rank":3,"name":"쿠팡플레이"}]}`,
		"movie": `{"category":{"key":"movie","name_ko":"영화 앱"},"rankings":[{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"}]}`,
		"phone": `{"category":{"key":"phone","name_ko":"스마트폰"},"rankings":[{"rank":1,"name":"삼성전자"},{"rank":2,"name":"Apple"}]}`,
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v2/categories" {
			io.WriteString(w, `{"categories":[{"slug":"ott"},{"slug":"movie"},{"slug":"phone"}]}`)
			return
		}
		slug := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v2/categories/"), "/")[0]
		f.rankings.Add(1)
		if body, ok := data[slug]; ok && !f.down.Load() {
			io.WriteString(w, body)
			return
		}
		http.Error(w, "unavailable", http.StatusInternalServerError)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type env struct {
	refresher *snapshot.Refresher
	holder    *snapshot.Holder
	server    http.Handler
	clock     *clock
}

func setup(t *testing.T, gr *fakeGenRank) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, testdb.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	aliases := match.NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	client := genrank.NewClient(gr.srv.URL, "k")
	clk := &clock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)} // 2026-W51
	holder := &snapshot.Holder{}

	situations := []situation.Situation{{ID: "s", Name: "자취", Items: []situation.SituationItem{{Label: "영상 스트리밍", Category: "ott"}}}}
	r := &snapshot.Refresher{
		Source: st, Aliases: aliases, Holder: holder, Now: clk.Now, Log: log,
		Runner: &collector.Collector{Source: client, Store: st, Log: log},
		Slugs: func(context.Context) []string {
			return collector.SituationSlugs(situations, []string{"movie", "phone"})
		},
	}
	return &env{refresher: r, holder: holder, clock: clk,
		server: (&api.Handler{State: holder, Situations: situations}).Routes()}
}

func (e *env) post(t *testing.T, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	e.server.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *env) get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestFullPipeline(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	ctx := context.Background()

	if code, _ := e.post(t, "/api/receipt", `{"items":["넷플릭스"]}`); code != http.StatusServiceUnavailable {
		t.Fatalf("before the first collection the API must answer 503, got %d", code)
	}

	e.refresher.Check(ctx)

	if code, st := e.get(t, "/api/status"); code != 200 || st["ready"] != true || st["week"] != "2026-W51" || st["categories"].(float64) != 3 {
		t.Fatalf("status = %v", st)
	}

	_, out := e.post(t, "/api/receipt", `{"items":["넷플릭스","samsung","쿠팡","에어팟"]}`)
	lines := out["lines"].([]any)
	status := func(i int) string { return lines[i].(map[string]any)["status"].(string) }
	if status(0) != "matched" || status(1) != "matched" || status(2) != "matched" || status(3) != "none" {
		t.Fatalf("lines = %v", lines)
	}
	if rank := lines[0].(map[string]any)["best"].(map[string]any)["rank"].(float64); rank != 1 {
		t.Fatalf("넷플릭스 best rank = %v, want 1", rank)
	}

	code, card := e.get(t, "/api/brands/"+match.Key("넷플릭스"))
	summary := card["card"].(map[string]any)["summary"].(map[string]any)
	if code != 200 || summary["categories"].(float64) != 2 || summary["firstPlace"].(float64) != 2 {
		t.Fatalf("card = %v", card)
	}
	code, sit := e.get(t, "/api/situations/s")
	picks := sit["items"].([]any)[0].(map[string]any)["picks"].([]any)
	if code != 200 || sit["found"].(float64) != 1 || picks[0].(map[string]any)["name"] != "넷플릭스" {
		t.Fatalf("situation = %v", sit)
	}
}

func TestSameWeekIsNotCollectedTwice(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	ctx := context.Background()

	e.refresher.Check(ctx)
	first := gr.rankings.Load()
	e.refresher.Check(ctx)
	if gr.rankings.Load() != first {
		t.Fatalf("a second check in the same week fetched %d more categories", gr.rankings.Load()-first)
	}
}

func TestRestartServesStoredSnapshotWithoutFetching(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())
	fetched := gr.rankings.Load()

	// A new process: empty Holder, same database.
	e.holder.Set(nil)
	if err := e.refresher.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.holder.Current() == nil || gr.rankings.Load() != fetched {
		t.Fatalf("a restart must serve the stored snapshot and not call GenRank (state=%v)", e.holder.Current())
	}
}

func TestNextWeekFailureKeepsServingLastWeek(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	ctx := context.Background()
	e.refresher.Check(ctx)

	e.clock.t = e.clock.t.AddDate(0, 0, 7) // 2026-W52
	gr.down.Store(true)
	e.refresher.Check(ctx)

	if s := e.holder.Current(); s == nil || s.Week != "2026-W51" {
		t.Fatalf("with GenRank down the previous week must keep serving, got %+v", s)
	}
	if code, _ := e.post(t, "/api/receipt", `{"items":["넷플릭스"]}`); code != 200 {
		t.Fatalf("receipt status = %d", code)
	}

	// GenRank recovers: the next check finishes the week.
	gr.down.Store(false)
	e.refresher.Check(ctx)
	if s := e.holder.Current(); s == nil || s.Week != "2026-W52" {
		t.Fatalf("after recovery the new week must be served, got %+v", s)
	}

	// Two finished weeks are stored, so the answers now carry the comparison.
	if _, st := e.get(t, "/api/status"); st["prevWeek"] != "2026-W51" {
		t.Fatalf("status = %v, want prevWeek 2026-W51", st)
	}
	_, sit := e.get(t, "/api/situations/s")
	pick := sit["items"].([]any)[0].(map[string]any)["picks"].([]any)[0].(map[string]any)
	if sit["prevWeek"] != "2026-W51" || pick["trend"] != "same" {
		t.Fatalf("situation = %v, want prevWeek and a same trend", sit)
	}
}

func TestWrongAPIKeyServesNothing(t *testing.T) {
	gr := newFakeGenRank(t, "other-key")
	e := setup(t, gr)
	e.refresher.Check(context.Background())
	if e.holder.Current() != nil {
		t.Fatal("a rejected key must not produce a snapshot")
	}
}

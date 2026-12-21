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
	"picklist/application/lookup"
	"picklist/application/snapshot"
	"picklist/domain/match"
	"picklist/domain/situation"
	"picklist/infrastructure/genrank"
	"picklist/infrastructure/store"
	"picklist/test/testdb"
)

// fakeGenRank serves the category list and one ranking per category in the
// shape of the real API, and counts calls so tests can tell what was fetched.
type fakeGenRank struct {
	srv      *httptest.Server
	rankings atomic.Int32
	lists    atomic.Int32
	asked    atomic.Int32 // searches by words (the q parameter)
	down     atomic.Bool
	listDown atomic.Bool  // the category list route fails
	matrices atomic.Int32 // matrix calls
	week     atomic.Value // the week_start the source reports
}

func newFakeGenRank(t *testing.T, key string) *fakeGenRank {
	f := &fakeGenRank{}
	f.week.Store("2026-12-13")
	ranking := func(name, rows string) string {
		return `{"category":{"key":"x","name_ko":"` + name + `"},"week_start":"` + f.week.Load().(string) +
			`","previous_week":"2026-12-06","rankings":[` + rows + `]}`
	}
	data := func() map[string]string {
		return map[string]string{
			"ott":    ranking("영상 스트리밍 앱", `{"rank":1,"name":"넷플릭스","previous_rank":2},{"rank":2,"name":"TVING","previous_rank":1},{"rank":3,"name":"쿠팡플레이"}`),
			"movie":  ranking("영화 앱", `{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"}`),
			"phone":  ranking("스마트폰", `{"rank":1,"name":"삼성전자"},{"rank":2,"name":"Apple"}`),
			"fridge": ranking("주방 가전 세트", `{"rank":1,"name":"LG전자"},{"rank":2,"name":"삼성전자"}`),
			"major":  ranking("대형 가전", `{"rank":1,"name":"LG전자"},{"rank":2,"name":"삼성전자"}`),
		}
	}
	list := `{"total":6,"categories":[
	  {"key":"fridge","name_ko":"주방 가전 세트","level":3,"parent_key":"products","brands":30,"leaders":[]},
	  {"key":"ott","name_ko":"영상 스트리밍 앱","level":3,"parent_key":"software","brands":50,"leaders":[{"name":"넷플릭스","score":9}]},
	  {"key":"movie","name_ko":"영화 앱","level":3,"parent_key":"software","brands":20,"leaders":[]},
	  {"key":"phone","name_ko":"스마트폰","level":3,"parent_key":"products","brands":40,"leaders":[]},
	  {"key":"major","name_ko":"대형 가전","level":3,"parent_key":"products","brands":400,"leaders":[{"name":"LG전자","score":9},{"name":"삼성전자","score":8}]},
	  {"key":"cooking","name_ko":"요리 도구","level":3,"parent_key":"products","brands":30,"leaders":[{"name":"휘슬러","score":5}]}]}`

	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v2/categories" {
			if r.URL.Query().Get("q") != "" {
				f.asked.Add(1)
				io.WriteString(w, `{"categories":[{"key":"cooking","name_ko":"요리 도구","level":3,"brands":30,"leaders":[{"name":"휘슬러","score":5}]}]}`)
				return
			}
			f.lists.Add(1)
			if f.listDown.Load() {
				http.Error(w, "unavailable", http.StatusInternalServerError)
				return
			}
			io.WriteString(w, list)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/matrix") {
			f.matrices.Add(1)
			io.WriteString(w, `{"window":{"from_week":"2026-11-22","to_week":"`+f.week.Load().(string)+`"},
			  "surfaces":[{"model_id":"openai/gpt-6","name":"GPT","role":"scored","weight":25},{"model_id":"anthropic/claude-5","name":"Claude","role":"scored","weight":19}],
			  "rows":[{"id":"a","name":"LG전자","cells":[{"model_id":"openai/gpt-6","trials":32,"mentions":4},{"model_id":"anthropic/claude-5","trials":32,"mentions":3}]},
			          {"id":"b","name":"삼성전자","cells":[{"model_id":"openai/gpt-6","trials":32,"mentions":3},{"model_id":"anthropic/claude-5","trials":32,"mentions":0}]}]}`)
			return
		}
		slug := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v2/categories/"), "/")[0]
		f.rankings.Add(1)
		if body, ok := data()[slug]; ok && !f.down.Load() {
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
	terms := map[string][]string{"냉장고": {"major"}}

	situations := []situation.Situation{
		{ID: "s", Name: "자취", Items: []situation.SituationItem{{Label: "영상 스트리밍", Category: "ott"}}},
		{ID: "appliances", Name: "가전", Items: []situation.SituationItem{{Label: "냉장고", Category: "fridge"}}},
	}
	r := &snapshot.Refresher{
		Source: st, Aliases: aliases, Terms: terms, Holder: holder, Now: clk.Now, Log: log,
		Runner: &collector.Collector{Source: client, Store: st, Log: log},
		Slugs: func(context.Context) []string {
			return collector.SituationSlugs(situations, []string{"movie", "phone"})
		},
	}
	search := &lookup.Service{
		Source: client, Store: st, States: holder, Reloader: r, Log: log,
		Budget: lookup.NewBudget(10, time.Now),
	}
	return &env{refresher: r, holder: holder, clock: clk,
		server: (&api.Handler{State: holder, Situations: situations, Lookup: search}).Routes()}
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

	if code, st := e.get(t, "/api/status"); code != 200 || st["ready"] != true || st["week"] != "2026-12-13" || st["categories"].(float64) != 4 {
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
	// The source's own previous_rank is enough: the first stored week already shows changes.
	if first := picks[0].(map[string]any); first["trend"] != "up" || sit["prevWeek"] != "2026-12-06" {
		t.Fatalf("first pick = %v, prevWeek = %v", first, sit["prevWeek"])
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
	gr.week.Store("2026-12-20")
	gr.down.Store(true)
	e.refresher.Check(ctx)

	if s := e.holder.Current(); s == nil || s.Week != "2026-12-13" {
		t.Fatalf("with GenRank down the previous week must keep serving, got %+v", s)
	}
	if code, _ := e.post(t, "/api/receipt", `{"items":["넷플릭스"]}`); code != 200 {
		t.Fatalf("receipt status = %d", code)
	}

	// GenRank recovers: the next check finishes the week.
	gr.down.Store(false)
	e.refresher.Check(ctx)
	if s := e.holder.Current(); s == nil || s.Week != "2026-12-20" {
		t.Fatalf("after recovery the new week must be served, got %+v", s)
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

func TestSearchFindsCategoriesByNameTermAndQuestion(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())
	listCalls := gr.lists.Load()
	if listCalls != 1 {
		t.Fatalf("the category list was fetched %d times in one collection, want 1", listCalls)
	}

	// By part of the name: no call to the source.
	_, out := e.get(t, "/api/search?q=%EC%8A%A4%EB%A7%88%ED%8A%B8%ED%8F%B0") // 스마트폰
	cats := out["categories"].([]any)
	if len(cats) != 1 || cats[0].(map[string]any)["key"] != "phone" {
		t.Fatalf("by name: %v", out)
	}
	// By a listed term: 냉장고 is in no category name.
	_, out = e.get(t, "/api/search?q=%EB%83%89%EC%9E%A5%EA%B3%A0")
	cats = out["categories"].([]any)
	if len(cats) != 1 || cats[0].(map[string]any)["key"] != "major" || cats[0].(map[string]any)["via"] != "term" {
		t.Fatalf("by term: %v", out)
	}
	leaders := cats[0].(map[string]any)["leaders"].([]any)
	if len(leaders) != 2 || leaders[0].(map[string]any)["name"] != "LG전자" {
		t.Fatalf("the top three of every category come with the list: %v", leaders)
	}
	if gr.asked.Load() != 0 {
		t.Fatal("name and term searches must not ask the source")
	}
	// By meaning: nothing local fits, so the source is asked once and remembered.
	for i := 0; i < 3; i++ {
		_, out = e.get(t, "/api/search?q=%ED%9C%98%EC%8A%AC%EB%9F%AC%20%EB%83%84%EB%B9%84") // 휘슬러 냄비
		cats = out["categories"].([]any)
		if len(cats) != 1 || cats[0].(map[string]any)["key"] != "cooking" {
			t.Fatalf("by question: %v", out)
		}
	}
	if gr.asked.Load() != 1 {
		t.Fatalf("the source was asked %d times, want 1", gr.asked.Load())
	}
}

func TestCategoryPageFetchesWhatTheWeeklyRunDidNotCollect(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())
	before := gr.rankings.Load()

	// "major" is in the category list but is not used by any situation.
	code, page := e.get(t, "/api/categories/major")
	picks := page["picks"].([]any)
	if code != 200 || page["complete"] != true || len(picks) != 2 || picks[0].(map[string]any)["name"] != "LG전자" {
		t.Fatalf("page = %v", page)
	}
	if gr.rankings.Load() != before+1 {
		t.Fatalf("one fetch expected, got %d", gr.rankings.Load()-before)
	}

	// The second visit, and a restart, are served from storage.
	e.get(t, "/api/categories/major")
	if err := e.refresher.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, page = e.get(t, "/api/categories/major"); page["complete"] != true || gr.rankings.Load() != before+1 {
		t.Fatalf("stored ranking must be reused: page=%v calls=%d", page, gr.rankings.Load()-before)
	}

	// And its brands are now known to the rest of the service.
	if code, _ := e.get(t, "/api/brands/"+match.Key("LG전자")); code != 200 {
		t.Fatalf("brand card status = %d, want 200 after the ranking was added", code)
	}
}

func TestUnknownCategoryNeverCostsACall(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())
	before := gr.rankings.Load()
	if code, _ := e.get(t, "/api/categories/not-in-the-list"); code != http.StatusNotFound || gr.rankings.Load() != before {
		t.Fatalf("status=%d calls=%d", code, gr.rankings.Load()-before)
	}
}

func TestAWeekCollectedWithoutTheCategoryListGetsItOnTheNextCheck(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	gr.listDown.Store(true)
	e := setup(t, gr)
	ctx := context.Background()

	e.refresher.Check(ctx) // the rankings are collected, the list is not
	if e.holder.Current() == nil {
		t.Fatal("the rankings must be served even without the list")
	}
	if _, out := e.get(t, "/api/search?q=%EC%8A%A4%EB%A7%88%ED%8A%B8%ED%8F%B0"); len(out["categories"].([]any)) != 0 {
		t.Fatalf("without the list a category name finds nothing: %v", out)
	}

	gr.listDown.Store(false)
	e.refresher.Check(ctx) // the week is already collected; only the list is missing
	if _, out := e.get(t, "/api/search?q=%EC%8A%A4%EB%A7%88%ED%8A%B8%ED%8F%B0"); len(out["categories"].([]any)) != 1 {
		t.Fatalf("after the backfill search must work: %v", out)
	}
	before := gr.lists.Load()
	e.refresher.Check(ctx)
	if gr.lists.Load() != before {
		t.Fatal("the list must not be fetched again once it is stored")
	}
}

func TestCategoryPageShowsHowFarTheAIsAgreeAndKeepsItForTheWeek(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())

	_, page := e.get(t, "/api/categories/major")
	ais := page["ais"].([]any)
	agreement := page["agreement"].(map[string]any)
	if len(ais) != 2 || ais[0].(map[string]any)["label"] != "ChatGPT" || ais[1].(map[string]any)["label"] != "Claude" {
		t.Fatalf("ais = %v", ais)
	}
	lg := agreement[match.Key("LG전자")].(map[string]any)
	samsung := agreement[match.Key("삼성전자")].(map[string]any)
	if lg["count"].(float64) != 2 || samsung["count"].(float64) != 1 || samsung["total"].(float64) != 2 {
		t.Fatalf("lg=%v samsung=%v; Claude never named Samsung", lg, samsung)
	}
	cells := samsung["cells"].([]any)
	if cells[1].(map[string]any)["mentions"].(float64) != 0 || cells[1].(map[string]any)["trials"].(float64) != 32 {
		t.Fatalf("cells = %v", cells)
	}

	// Visiting again, and after a restart, costs no further matrix call.
	e.get(t, "/api/categories/major")
	if err := e.refresher.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.get(t, "/api/categories/major")
	if gr.matrices.Load() != 1 {
		t.Fatalf("matrix fetched %d times, want once", gr.matrices.Load())
	}
}

func TestSituationShowsUnanimousAndSplitOnceTheMatricesAreWarmed(t *testing.T) {
	gr := newFakeGenRank(t, "k")
	e := setup(t, gr)
	e.refresher.Check(context.Background())

	// The first visit finds no stored matrix: it answers at once and starts filling them in.
	_, first := e.get(t, "/api/situations/appliances")
	if first["agreementReady"] != false {
		t.Fatalf("first answer = %v", first)
	}

	var ready map[string]any
	for i := 0; i < 200; i++ {
		if _, got := e.get(t, "/api/situations/appliances"); got["agreementReady"] == true {
			ready = got
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ready == nil {
		t.Fatal("the matrices were never warmed")
	}
	// LG: 2 of 2 AIs; Samsung: 1 of 2 (Claude never named it).
	unanimous := ready["unanimous"].([]any)
	split := ready["split"].([]any)
	if len(unanimous) != 1 || unanimous[0].(map[string]any)["name"] != "LG전자" {
		t.Fatalf("unanimous = %v", unanimous)
	}
	if len(split) != 1 || split[0].(map[string]any)["name"] != "삼성전자" || split[0].(map[string]any)["count"].(float64) != 1 {
		t.Fatalf("split = %v", split)
	}
	if n := gr.matrices.Load(); n != 1 {
		t.Fatalf("%d matrix calls for one category, want 1", n)
	}
	e.get(t, "/api/situations/appliances")
	if gr.matrices.Load() != 1 {
		t.Fatal("once stored, a visit costs no call")
	}
}

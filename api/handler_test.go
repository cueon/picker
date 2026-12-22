package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"picker/application/lookup"
	"picker/application/snapshot"
	"picker/domain/index"
	"picker/domain/match"
	"picker/domain/ranking"
	"picker/domain/receipt"
	"picker/domain/situation"
)

type fixedState struct{ s *snapshot.State }

func (f fixedState) Current() *snapshot.State { return f.s }

func testState() *snapshot.State {
	payloads := map[string][]byte{
		"ott":   []byte(`{"category":"영상 스트리밍 앱","rankings":[{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"},{"rank":3,"name":"쿠팡플레이"}]}`),
		"movie": []byte(`{"category":"영화 앱","rankings":[{"rank":1,"name":"넷플릭스"}]}`),
		"phone": []byte(`{"category":"스마트폰","rankings":[{"rank":1,"name":"삼성전자"},{"rank":2,"name":"Apple"}]}`),
		"bad":   []byte(`not json`),
	}
	aliases := match.NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	s, _ := snapshot.NewState("2026-W51", payloads, aliases)
	return s
}

func newServer(s *snapshot.State) http.Handler {
	h := &Handler{State: fixedState{s}, Situations: []situation.Situation{{ID: "move", Name: "자취 시작", Items: []situation.SituationItem{
		{Label: "영상 스트리밍", Category: "ott", Service: true},
		{Label: "전자레인지", Category: "oven"},
	}}}}
	return h.Routes()
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestReceiptLines(t *testing.T) {
	h := newServer(testState())
	rec, out := do(t, h, "POST", "/api/receipt", `{"items":["넷플릭스","Samsung","쿠팡","에어팟","  ","넷플릭스"]}`)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	lines := out["lines"].([]any)
	if len(lines) != 4 { // blank and duplicate dropped
		t.Fatalf("lines = %d, want 4: %v", len(lines), lines)
	}
	want := []string{receipt.StatusMatched, receipt.StatusMatched, receipt.StatusMatched, receipt.StatusNone}
	for i, l := range lines {
		if got := l.(map[string]any)["status"]; got != want[i] {
			t.Fatalf("line %d status = %v, want %s", i, got, want[i])
		}
	}
	// "넷플릭스" appears in 2 categories; its best rank is 1.
	first := lines[0].(map[string]any)
	if first["categories"].(float64) != 2 || first["best"].(map[string]any)["rank"].(float64) != 1 {
		t.Fatalf("first line = %v", first)
	}
	sum := out["summary"].(map[string]any)
	if sum["matched"].(float64) != 3 || sum["total"].(float64) != 4 {
		t.Fatalf("summary = %v", sum)
	}
}

func TestReceiptNeverPrintsRankForUncertainMatch(t *testing.T) {
	h := newServer(testState())
	_, out := do(t, h, "POST", "/api/receipt", `{"items":["넷플릭수"]}`)
	line := out["lines"].([]any)[0].(map[string]any)
	if line["status"] != receipt.StatusSuggest || line["best"] != nil || line["candidates"] == nil {
		t.Fatalf("a typo must be offered as a suggestion, not ranked: %v", line)
	}
}

func TestReceiptValidation(t *testing.T) {
	h := newServer(testState())
	for name, body := range map[string]string{
		"깨진 JSON": `{`,
		"빈 목록":    `{"items":[]}`,
		"공백뿐":     `{"items":["  ",""]}`,
	} {
		if rec, _ := do(t, h, "POST", "/api/receipt", body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status %d, want 400", name, rec.Code)
		}
	}
}

func TestReceiptCapsItems(t *testing.T) {
	items := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		items = append(items, "물건"+string(rune('가'+i)))
	}
	b, _ := json.Marshal(map[string]any{"items": items})
	_, out := do(t, newServer(testState()), "POST", "/api/receipt", string(b))
	if n := len(out["lines"].([]any)); n != receipt.MaxItems {
		t.Fatalf("lines = %d, want %d", n, receipt.MaxItems)
	}
}

func TestBrandCard(t *testing.T) {
	h := newServer(testState())
	rec, out := do(t, h, "GET", "/api/brands/"+match.Key("넷플릭스"), "")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	card := out["card"].(map[string]any)
	if card["summary"].(map[string]any)["firstPlace"].(float64) != 2 {
		t.Fatalf("card = %v", card)
	}
	if rec, _ := do(t, h, "GET", "/api/brands/없는브랜드", ""); rec.Code != 404 {
		t.Fatalf("unknown brand status = %d, want 404", rec.Code)
	}
}

func TestStatus(t *testing.T) {
	h := newServer(testState())
	if _, out := do(t, h, "GET", "/api/status", ""); out["ready"] != true || out["week"] != "2026-W51" {
		t.Fatalf("status = %v", out)
	}
}

func TestNotReadyBeforeFirstSnapshot(t *testing.T) {
	h := newServer(nil)
	if rec, _ := do(t, h, "POST", "/api/receipt", `{"items":["a"]}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if _, out := do(t, h, "GET", "/api/status", ""); out["ready"] != false {
		t.Fatalf("status = %v", out)
	}
}

func TestSituationList(t *testing.T) {
	h := newServer(testState())
	_, out := do(t, h, "GET", "/api/situations", "")
	list := out["situations"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("situations = %v", out)
	}
	if _, leaked := list[0].(map[string]any)["items"]; leaked {
		t.Fatal("the list must not carry the category slugs")
	}
}

func TestSituationResult(t *testing.T) {
	h := newServer(testState())
	rec, out := do(t, h, "GET", "/api/situations/move", "")
	if rec.Code != 200 || out["week"] != "2026-W51" || out["found"].(float64) != 1 {
		t.Fatalf("status %d: %v", rec.Code, out)
	}
	items := out["items"].([]any)
	first := items[0].(map[string]any)
	if first["found"] != true || first["picks"].([]any)[0].(map[string]any)["name"] != "넷플릭스" {
		t.Fatalf("first item = %v", first)
	}
	if items[1].(map[string]any)["found"] != false {
		t.Fatalf("a category missing from the snapshot must be reported, got %v", items[1])
	}
	if _, ok := out["favorites"].([]any); !ok {
		t.Fatalf("favorites must always be a list, got %v", out["favorites"])
	}
	if rec, _ := do(t, h, "GET", "/api/situations/none", ""); rec.Code != 404 {
		t.Fatalf("unknown situation status = %d, want 404", rec.Code)
	}
}

func TestAnswersCarryRankChangesFromTheSourceEvenInTheFirstWeek(t *testing.T) {
	// The source says Netflix was 2nd last week and TVING 1st; no earlier snapshot of ours is needed.
	payloads := map[string][]byte{
		"ott": []byte(`{"category":{"key":"ott","name_ko":"영상 스트리밍 앱"},"week_start":"2026-12-20","previous_week":"2026-12-13",
			"rankings":[{"rank":1,"name":"넷플릭스","previous_rank":2},{"rank":2,"name":"TVING","previous_rank":1},{"rank":3,"name":"쿠팡플레이"}]}`),
	}
	cur, _ := snapshot.NewState("2026-12-20", payloads, nil)
	h := newServer(cur)

	_, out := do(t, h, "GET", "/api/situations/move", "")
	if out["prevWeek"] != "2026-12-13" {
		t.Fatalf("prevWeek = %v", out["prevWeek"])
	}
	picks := out["items"].([]any)[0].(map[string]any)["picks"].([]any)
	want := []string{"up", "down", "new"}
	for i, p := range picks {
		if got := p.(map[string]any)["trend"]; got != want[i] {
			t.Errorf("pick %d trend = %v, want %s", i, got, want[i])
		}
	}
	if first := picks[0].(map[string]any); first["prevRank"].(float64) != 2 {
		t.Fatalf("first pick = %v", first)
	}

	_, brand := do(t, h, "GET", "/api/brands/"+match.Key("넷플릭스"), "")
	app := brand["card"].(map[string]any)["appearances"].([]any)[0].(map[string]any)
	if brand["prevWeek"] != "2026-12-13" || app["trend"] != "up" {
		t.Fatalf("brand = %v", brand)
	}
}

// search and category pages --------------------------------------------

type fakeLookup struct {
	matrices   map[string]ranking.Matrix // what is "stored"
	warmed     []string
	query      string
	key        string
	err        error
	incomplete bool // the category page has only the top three
	asked      map[string][]string
}

func (f *fakeLookup) Search(_ context.Context, q string) (lookup.SearchResult, error) {
	f.query = q
	return lookup.SearchResult{Week: "2026-12-20", Query: q, Categories: []lookup.CategoryHit{{Key: "vacuums", Name: "청소기"}}}, f.err
}

func (f *fakeLookup) StoredMatrices(_ context.Context, keys []string) map[string]ranking.Matrix {
	out := map[string]ranking.Matrix{}
	for _, k := range keys {
		if m, ok := f.matrices[k]; ok {
			out[k] = m
		}
	}
	return out
}

func (f *fakeLookup) Topic(_ context.Context, q string) (situation.Situation, situation.Result, error) {
	f.query = q
	if f.err != nil {
		return situation.Situation{}, situation.Result{}, f.err
	}
	sit := situation.NewTopic(q, "", []situation.SituationItem{{Label: "사료", Category: "products-pets-food"}})
	picks := []index.Pick{{BrandID: "royal", Name: "로얄캐닌", Rank: 1}}
	return sit, situation.Result{ID: "topic", Name: q, Topic: true, Items: []situation.Item{{Label: "사료", Found: true, Picks: picks}}, Found: 1}, nil
}

func (f *fakeLookup) Warm(keys []string) { f.warmed = append(f.warmed, keys...) }

func (f *fakeLookup) Asked(keys []string, _ int) map[string][]string {
	out := map[string][]string{}
	for _, k := range keys {
		if q, ok := f.asked[k]; ok {
			out[k] = q
		}
	}
	return out
}

func (f *fakeLookup) Category(_ context.Context, key string) (lookup.Page, error) {
	f.key = key
	return lookup.Page{Week: "2026-12-20", Key: key, Name: "청소기", Complete: !f.incomplete}, f.err
}

func serverWith(f *fakeLookup, limit *Limiter) http.Handler {
	return (&Handler{State: fixedState{testState()}, Lookup: f, Limit: limit}).Routes()
}

func TestSearchAndCategoryRoutes(t *testing.T) {
	f := &fakeLookup{}
	h := serverWith(f, nil)

	rec, out := do(t, h, "GET", "/api/search?q=%EC%B2%AD%EC%86%8C%EA%B8%B0", "")
	if rec.Code != 200 || f.query != "청소기" || len(out["categories"].([]any)) != 1 {
		t.Fatalf("status=%d query=%q body=%v", rec.Code, f.query, out)
	}
	rec, out = do(t, h, "GET", "/api/categories/products-home-vacuums", "")
	if rec.Code != 200 || f.key != "products-home-vacuums" || out["complete"] != true {
		t.Fatalf("status=%d key=%q body=%v", rec.Code, f.key, out)
	}
}

func TestSearchCutsALongQuery(t *testing.T) {
	f := &fakeLookup{}
	long := strings.Repeat("가", 500)
	do(t, serverWith(f, nil), "GET", "/api/search?q="+long, "")
	if n := len([]rune(f.query)); n != maxQueryLen {
		t.Fatalf("query length = %d, want %d", n, maxQueryLen)
	}
}

func TestLookupErrorsBecomeStatuses(t *testing.T) {
	cases := map[string]struct {
		err  error
		want int
	}{
		"not ready": {lookup.ErrNotReady, http.StatusServiceUnavailable},
		"not found": {lookup.ErrNotFound, http.StatusNotFound},
		"other":     {errors.New("boom"), http.StatusInternalServerError},
	}
	for name, c := range cases {
		h := serverWith(&fakeLookup{err: c.err}, nil)
		if rec, _ := do(t, h, "GET", "/api/categories/x", ""); rec.Code != c.want {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, c.want)
		}
	}
}

func TestSearchAndCategoryAreRateLimitedButStatusIsNot(t *testing.T) {
	h := serverWith(&fakeLookup{}, NewLimiter(1, time.Now))
	if rec, _ := do(t, h, "GET", "/api/search?q=aa", ""); rec.Code != 200 {
		t.Fatalf("first search = %d", rec.Code)
	}
	if rec, _ := do(t, h, "GET", "/api/search?q=aa", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second search = %d, want 429", rec.Code)
	}
	for i := 0; i < 5; i++ {
		if rec, _ := do(t, h, "GET", "/api/status", ""); rec.Code != 200 {
			t.Fatalf("/api/status must not be limited, got %d", rec.Code)
		}
	}
}

func TestWithoutLookupTheRoutesDoNotExist(t *testing.T) {
	if rec, _ := do(t, newServer(testState()), "GET", "/api/search?q=aa", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestSituationCarriesAgreementOnceTheMatricesAreStored(t *testing.T) {
	m := ranking.Matrix{Surfaces: []ranking.Surface{
		{ModelID: "openai/x", Role: "scored"}, {ModelID: "anthropic/y", Role: "scored"},
	}, Rows: []ranking.MatrixRow{{Name: "넷플릭스", Cells: []ranking.Cell{
		{ModelID: "openai/x", Trials: 32, Mentions: 3}, {ModelID: "anthropic/y", Trials: 32, Mentions: 2},
	}}}}
	f := &fakeLookup{matrices: map[string]ranking.Matrix{"ott": m}}
	h := (&Handler{State: fixedState{testState()}, Lookup: f, Situations: []situation.Situation{{
		ID: "s", Name: "x", Items: []situation.SituationItem{{Label: "영상", Category: "ott"}},
	}}}).Routes()

	rec := get(t, h, "/api/situations/s")
	var out struct {
		AgreementReady bool `json:"agreementReady"`
		Unanimous      []struct{ Name string }
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if !out.AgreementReady || len(out.Unanimous) != 1 || out.Unanimous[0].Name != "넷플릭스" {
		t.Fatalf("body = %s", rec.Body)
	}
	if len(f.warmed) != 0 || !strings.Contains(rec.Header().Get("Cache-Control"), "max-age=300") {
		t.Fatalf("everything was stored, so nothing is warmed and the answer is kept: warmed=%v cc=%q", f.warmed, rec.Header().Get("Cache-Control"))
	}
}

func TestSituationWarmsMissingMatricesAndIsKeptBrieflyUntilThen(t *testing.T) {
	f := &fakeLookup{}
	h := (&Handler{State: fixedState{testState()}, Lookup: f, Situations: []situation.Situation{{
		ID: "s", Name: "x", Items: []situation.SituationItem{{Label: "영상", Category: "ott"}, {Label: "영화", Category: "movie"}},
	}}}).Routes()

	rec := get(t, h, "/api/situations/s")
	if len(f.warmed) != 2 || !strings.Contains(rec.Header().Get("Cache-Control"), "max-age=30") || strings.Contains(rec.Header().Get("Cache-Control"), "max-age=300") {
		t.Fatalf("warmed=%v cc=%q", f.warmed, rec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rec.Body.String(), `"agreementReady":false`) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestSituationWorksWithoutLookup(t *testing.T) {
	if rec := get(t, newServer(testState()), "/api/situations/move"); rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestTopicAnswersAChecklistMadeOnTheSpot(t *testing.T) {
	f := &fakeLookup{}
	rec, out := do(t, serverWith(f, nil), "GET", "/api/topics?q="+url.QueryEscape("고양이"), "")
	if rec.Code != 200 || f.query != "고양이" || out["topic"] != true || out["name"] != "고양이" || out["week"] == "" {
		t.Fatalf("status=%d query=%q body=%v", rec.Code, f.query, out)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("a complete topic is cacheable, got %q", cc)
	}
}

func TestTopicThatCannotBeMadeIsNotFoundWithAClearMessage(t *testing.T) {
	rec, _ := do(t, serverWith(&fakeLookup{err: lookup.ErrNotFound}, nil), "GET", "/api/topics?q=zzz", "")
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "체크리스트를 만들지 못했어요") {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestTopicIsRateLimitedLikeSearch(t *testing.T) {
	h := serverWith(&fakeLookup{}, NewLimiter(1, time.Now))
	if rec, _ := do(t, h, "GET", "/api/topics?q=aa", ""); rec.Code != 200 {
		t.Fatalf("first topic = %d", rec.Code)
	}
	if rec, _ := do(t, h, "GET", "/api/topics?q=aa", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second topic = %d, want 429", rec.Code)
	}
}

func TestTopicCarriesAgreementOnceTheMatricesAreStored(t *testing.T) {
	m := ranking.Matrix{Surfaces: []ranking.Surface{
		{ModelID: "openai/x", Role: "scored"}, {ModelID: "anthropic/y", Role: "scored"},
	}, Rows: []ranking.MatrixRow{{Name: "로얄캐닌", Cells: []ranking.Cell{
		{ModelID: "openai/x", Trials: 32, Mentions: 5}, {ModelID: "anthropic/y", Trials: 32, Mentions: 4},
	}}}}
	f := &fakeLookup{matrices: map[string]ranking.Matrix{"products-pets-food": m}}
	rec, out := do(t, serverWith(f, nil), "GET", "/api/topics?q="+url.QueryEscape("고양이"), "")
	if rec.Code != 200 || out["topic"] != true || out["agreementReady"] != true {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if u, _ := out["unanimous"].([]any); len(u) != 1 {
		t.Fatalf("unanimous = %v, want the one brand both AI services recommend", out["unanimous"])
	}
	if len(f.warmed) != 0 || !strings.Contains(rec.Header().Get("Cache-Control"), "max-age=300") {
		t.Fatalf("everything was stored, so nothing is warmed and the answer is kept: warmed=%v cc=%q", f.warmed, rec.Header().Get("Cache-Control"))
	}
}

func TestTopicWarmsMissingMatricesAndIsKeptBrieflyUntilThen(t *testing.T) {
	f := &fakeLookup{}
	rec, out := do(t, serverWith(f, nil), "GET", "/api/topics?q="+url.QueryEscape("고양이"), "")
	if len(f.warmed) != 1 || f.warmed[0] != "products-pets-food" {
		t.Fatalf("warmed = %v", f.warmed)
	}
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "max-age=30") || strings.Contains(cc, "max-age=300") || out["agreementReady"] != false {
		t.Fatalf("cc=%q body=%s", cc, rec.Body)
	}
}

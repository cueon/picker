package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"picklist/application/snapshot"
	"picklist/domain/match"
	"picklist/domain/receipt"
	"picklist/domain/situation"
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

func TestSearchAndStatus(t *testing.T) {
	h := newServer(testState())
	_, out := do(t, h, "GET", "/api/brands/search?q=넷", "")
	if r := out["results"].([]any); len(r) != 1 {
		t.Fatalf("search results = %v", r)
	}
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

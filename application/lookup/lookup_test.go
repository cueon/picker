package lookup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"picker/application/snapshot"
	"picker/domain/directory"
	"picker/domain/match"
	"picker/domain/questions"
	"picker/domain/ranking"
	"picker/domain/situation"
)

const week = "2026-12-20"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakes ----------------------------------------------------------------

type fakeSource struct {
	questions atomic.Int32 // SearchCategories calls
	rankings  atomic.Int32 // Rankings calls
	answer    []ranking.CategoryRef
	err       error
	rankWeek  string // week_start of fetched rankings
	rankBody  string
	gate      chan struct{} // when set, Rankings waits for it

	matrices   atomic.Int32 // Matrix calls
	matrix     ranking.Matrix
	mu         sync.Mutex // guards matrixErr, which a test changes while a warm runs
	matrixErr  error
	matrixGate chan struct{} // when set, Matrix waits for it
}

func (f *fakeSource) Matrix(context.Context, string) (ranking.Matrix, []byte, error) {
	f.matrices.Add(1)
	if f.matrixGate != nil {
		<-f.matrixGate
	}
	f.mu.Lock()
	err := f.matrixErr
	f.mu.Unlock()
	if err != nil {
		return ranking.Matrix{}, nil, err
	}
	raw, _ := json.Marshal(f.matrix)
	return f.matrix, raw, nil
}

func (f *fakeSource) SearchCategories(context.Context, string) ([]ranking.CategoryRef, error) {
	f.questions.Add(1)
	return f.answer, f.err
}

func (f *fakeSource) Rankings(_ context.Context, key string) (ranking.Category, []byte, error) {
	f.rankings.Add(1)
	if f.gate != nil {
		<-f.gate
	}
	if f.err != nil {
		return ranking.Category{}, nil, f.err
	}
	return ranking.Category{WeekStart: f.rankWeek}, []byte(f.rankBody), nil
}

type fakeStore struct {
	mu       sync.Mutex // visitors reach the store at the same time
	saved    map[string]string
	matrices map[string][]byte
}

func (s *fakeStore) SaveMatrix(_ context.Context, _ int64, key string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.matrices[key] = payload
	return nil
}

func (s *fakeStore) Matrix(_ context.Context, _ int64, key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.matrices[key]
	return p, ok, nil
}

func (s *fakeStore) SaveRaw(_ context.Context, _ int64, key string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved[key] = string(payload)
	return nil
}

type holder struct {
	mu sync.Mutex
	s  *snapshot.State
}

func (h *holder) Current() *snapshot.State { h.mu.Lock(); defer h.mu.Unlock(); return h.s }

// reloader makes the saved ranking visible, like the real Refresher does.
type reloader struct {
	h     *holder
	store *fakeStore
	cats  map[string]string
	calls atomic.Int32
}

func (r *reloader) Reload(context.Context) error {
	r.calls.Add(1)
	payloads := map[string][]byte{}
	for k, v := range r.cats {
		payloads[k] = []byte(v)
	}
	for k, v := range r.store.saved {
		payloads[k] = []byte(v)
	}
	st, _ := snapshot.NewState(week, payloads, nil)
	cur := r.h.Current()
	st.SnapshotID, st.Directory = cur.SnapshotID, cur.Directory
	r.h.mu.Lock()
	r.h.s = st
	r.h.mu.Unlock()
	return nil
}

func rankingJSON(name string, brands ...string) string {
	rows := ""
	for i, b := range brands {
		if i > 0 {
			rows += ","
		}
		rows += `{"rank":` + string(rune('1'+i)) + `,"name":"` + b + `"}`
	}
	return `{"category":{"key":"k","name_ko":"` + name + `"},"week_start":"` + week + `","rankings":[` + rows + `]}`
}

func newService(t *testing.T, src *fakeSource, budget int) (*Service, *holder, *fakeStore) {
	t.Helper()
	cats := ranking.CategoryList{Categories: []ranking.CategoryRef{
		{Key: "vacuums", Name: "청소기 및 로봇청소기", Level: 3, Brands: 400, Leaders: []ranking.Leader{{Name: "Dyson"}, {Name: "LG전자"}, {Name: "로보락"}}},
		{Key: "major", Name: "대형 가전", Level: 3, Brands: 450, Leaders: []ranking.Leader{{Name: "LG전자"}}},
		{Key: "empty", Name: "비어 있음", Level: 3, Brands: 0},
	}}
	collected := map[string]string{"vacuums": rankingJSON("청소기 및 로봇청소기", "Dyson", "LG전자", "로보락")}
	payloads := map[string][]byte{}
	for k, v := range collected {
		payloads[k] = []byte(v)
	}
	st, _ := snapshot.NewState(week, payloads, nil)
	st.SnapshotID = 9
	st.Directory = directory.New(cats.Categories, map[string][]string{"냉장고": {"major"}})

	h := &holder{s: st}
	store := &fakeStore{saved: map[string]string{}, matrices: map[string][]byte{}}
	svc := &Service{
		Source: src, Store: store, States: h, Reloader: &reloader{h: h, store: store, cats: collected},
		Budget: NewBudget(budget, time.Now), Log: quiet, WarmRetry: 20 * time.Millisecond,
		Situations: []situation.Situation{
			{ID: "living-alone", Name: "자취 시작", Desc: "처음 혼자 살 때 챙길 것", Keywords: []string{"자취", "원룸"},
				Items: []situation.SituationItem{{Label: "청소기", Category: "vacuums"}, {Label: "대형 가전", Category: "major"}}},
		},
	}
	return svc, h, store
}

// search ---------------------------------------------------------------

func TestSearchByNameNeedsNoAPICall(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	res, err := svc.Search(context.Background(), "청소기")
	if err != nil || len(res.Categories) != 1 || res.Categories[0].Key != "vacuums" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if l := res.Categories[0].Leaders; len(l) != 3 || l[0].Name != "Dyson" || l[0].Rank != 1 {
		t.Fatalf("leaders = %+v", l)
	}
	if src.questions.Load() != 0 {
		t.Fatal("a local match must not call the API")
	}
}

func TestSearchByTermNeedsNoAPICall(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	res, _ := svc.Search(context.Background(), "냉장고")
	if len(res.Categories) != 1 || res.Categories[0].Key != "major" || res.Categories[0].Via != "term" || src.questions.Load() != 0 {
		t.Fatalf("res=%+v calls=%d", res, src.questions.Load())
	}
}

func TestSearchFindsASituationNextToCategories(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)

	res, _ := svc.Search(context.Background(), "자취")
	if len(res.Situations) != 1 || res.Situations[0].ID != "living-alone" || res.Situations[0].Items != 2 {
		t.Fatalf("situations = %+v", res.Situations)
	}
	if src.questions.Load() != 0 {
		t.Fatalf("a situation search must not spend a call, got %d", src.questions.Load())
	}

	// A word that is a category and means no situation leaves the situations empty, not missing.
	res, _ = svc.Search(context.Background(), "냉장고")
	if res.Situations == nil || len(res.Situations) != 0 || len(res.Categories) != 1 {
		t.Fatalf("res = %+v", res)
	}
}

func TestSearchDoesNotAskTheAPIWhenTheWordLedToASituation(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	// Nothing local fits "원룸" except the situation; asking the API would spend a call for nothing.
	res, _ := svc.Search(context.Background(), "원룸")
	if len(res.Situations) != 1 || src.questions.Load() != 0 {
		t.Fatalf("situations=%+v calls=%d", res.Situations, src.questions.Load())
	}
}

func TestSearchAsksTheAPIOnlyWhenNothingLocalFitsAndRemembersTheAnswer(t *testing.T) {
	src := &fakeSource{answer: []ranking.CategoryRef{{Key: "major", Name: "대형 가전", Brands: 450}}}
	svc, _, _ := newService(t, src, 10)

	for i := 0; i < 3; i++ {
		res, _ := svc.Search(context.Background(), "건조기 추천")
		if len(res.Categories) != 1 || res.Categories[0].Via != "question" || res.Limited {
			t.Fatalf("round %d: res=%+v", i, res)
		}
	}
	if n := src.questions.Load(); n != 1 {
		t.Fatalf("the API was asked %d times, want once (the answer is kept for the week)", n)
	}
}

func TestSearchRemembersThatNothingFitsToo(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	for i := 0; i < 3; i++ {
		svc.Search(context.Background(), "zzzzzz")
	}
	if n := src.questions.Load(); n != 1 {
		t.Fatalf("asked %d times, want once", n)
	}
}

func TestSearchIgnoresCategoriesTheListDoesNotKnow(t *testing.T) {
	src := &fakeSource{answer: []ranking.CategoryRef{{Key: "never-heard-of", Name: "?", Brands: 5}, {Key: "empty", Name: "비어 있음"}}}
	svc, _, _ := newService(t, src, 10)
	res, _ := svc.Search(context.Background(), "아무말대잔치")
	if len(res.Categories) != 0 {
		t.Fatalf("a result without a page to show must be dropped: %+v", res.Categories)
	}
}

func TestSearchSaysLimitedWhenTheBudgetIsUsedUp(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 0)
	res, err := svc.Search(context.Background(), "아무말대잔치")
	if err != nil || !res.Limited || src.questions.Load() != 0 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, src.questions.Load())
	}
}

func TestSearchPausesWhenTheSourceQuotaIsGone(t *testing.T) {
	src := &fakeSource{err: &ranking.LimitError{Quota: true, RetryAfter: 2 * time.Hour}}
	svc, _, _ := newService(t, src, 100)
	svc.Search(context.Background(), "첫째 질문")
	svc.Search(context.Background(), "둘째 질문")
	if n := src.questions.Load(); n != 1 {
		t.Fatalf("the API was called %d times; after a quota error nothing more may be spent", n)
	}
}

func TestSearchNotReady(t *testing.T) {
	svc := &Service{States: &holder{}, Budget: NewBudget(1, time.Now), Log: quiet}
	if _, err := svc.Search(context.Background(), "청소기"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("err = %v", err)
	}
}

// category page --------------------------------------------------------

func TestCategoryPageOfACollectedCategoryNeedsNoAPICall(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	page, err := svc.Category(context.Background(), "vacuums")
	if err != nil || !page.Complete || len(page.Picks) != 3 || page.Picks[0].Name != "Dyson" || src.rankings.Load() != 0 {
		t.Fatalf("page=%+v err=%v calls=%d", page, err, src.rankings.Load())
	}
}

func TestCategoryPageFetchesSavesAndServesAnUncollectedCategory(t *testing.T) {
	src := &fakeSource{rankWeek: week, rankBody: rankingJSON("대형 가전", "LG전자", "삼성전자")}
	svc, _, store := newService(t, src, 10)

	page, err := svc.Category(context.Background(), "major")
	if err != nil || !page.Complete || len(page.Picks) != 2 || page.Picks[0].Name != "LG전자" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if store.saved["major"] == "" {
		t.Fatal("the fetched ranking must be saved for the rest of the week")
	}
	if _, err := svc.Category(context.Background(), "major"); err != nil || src.rankings.Load() != 1 {
		t.Fatalf("a second visit must come from storage: calls=%d err=%v", src.rankings.Load(), err)
	}
}

func TestCategoryPageFallsBackToTheTopThreeWhenItCannotFetch(t *testing.T) {
	svc, _, _ := newService(t, &fakeSource{}, 0)
	page, err := svc.Category(context.Background(), "major")
	if err != nil || page.Complete || len(page.Leaders) != 1 || len(page.Picks) != 0 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

func TestCategoryPageRefusesKeysThatAreNotInTheList(t *testing.T) {
	src := &fakeSource{}
	svc, _, _ := newService(t, src, 10)
	for _, key := range []string{"made-up", "empty", ""} {
		if _, err := svc.Category(context.Background(), key); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	if src.rankings.Load() != 0 {
		t.Fatal("an unknown key must never cost an API call")
	}
}

func TestCategoryPageDoesNotMixWeeks(t *testing.T) {
	src := &fakeSource{rankWeek: "2026-12-27", rankBody: rankingJSON("대형 가전", "LG전자")}
	svc, _, store := newService(t, src, 10)
	page, _ := svc.Category(context.Background(), "major")
	if page.Complete || len(store.saved) != 0 {
		t.Fatalf("a ranking from another week must not be saved into this snapshot: %+v saved=%v", page, store.saved)
	}
}

func TestCategoryPageSharesOneDownloadBetweenSimultaneousVisitors(t *testing.T) {
	gate := make(chan struct{})
	src := &fakeSource{rankWeek: week, rankBody: rankingJSON("대형 가전", "LG전자"), gate: gate}
	svc, _, _ := newService(t, src, 10)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); svc.Category(context.Background(), "major") }()
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	if n := src.rankings.Load(); n != 1 {
		t.Fatalf("%d downloads for 5 simultaneous visitors, want 1", n)
	}
}

// matrix / agreement ----------------------------------------------------

func threeAIMatrix() ranking.Matrix {
	m := ranking.Matrix{Surfaces: []ranking.Surface{
		{ModelID: "openai/gpt", Name: "GPT", Role: "scored"},
		{ModelID: "anthropic/claude", Name: "Claude", Role: "scored"},
	}}
	m.Window.ToWeek = week
	m.Rows = []ranking.MatrixRow{
		{Name: "Dyson", Cells: []ranking.Cell{{ModelID: "openai/gpt", Trials: 32, Mentions: 5}, {ModelID: "anthropic/claude", Trials: 32, Mentions: 2}}},
		{Name: "LG전자", Cells: []ranking.Cell{{ModelID: "openai/gpt", Trials: 32, Mentions: 4}, {ModelID: "anthropic/claude", Trials: 32}}},
	}
	return m
}

func TestCategoryPageCarriesAgreementAndFetchesTheMatrixOnce(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix()}
	svc, _, store := newService(t, src, 10)

	for i := 0; i < 3; i++ {
		page, err := svc.Category(context.Background(), "vacuums")
		if err != nil || len(page.AIs) != 2 || page.AIs[0].Label != "ChatGPT" {
			t.Fatalf("round %d: page=%+v err=%v", i, page, err)
		}
		dyson, ok := page.Agreement["dyson"]
		if !ok || dyson.Count != 2 || dyson.Total != 2 {
			t.Fatalf("Dyson agreement = %+v ok=%v (keys %v)", dyson, ok, page.Agreement)
		}
		if lg := page.Agreement["lg전자"]; lg.Count != 1 {
			t.Fatalf("Claude never named LG, so the count is 1: %+v", lg)
		}
	}
	if n := src.matrices.Load(); n != 1 || len(store.matrices) != 1 {
		t.Fatalf("matrix fetched %d times, stored %d; want once and kept for the week", n, len(store.matrices))
	}
}

func TestCategoryPageWorksWithoutAMatrix(t *testing.T) {
	src := &fakeSource{matrixErr: errors.New("boom")}
	svc, _, _ := newService(t, src, 10)
	page, err := svc.Category(context.Background(), "vacuums")
	if err != nil || !page.Complete || len(page.Picks) != 3 || len(page.Agreement) != 0 || len(page.AIs) != 0 {
		t.Fatalf("a failing matrix must not break the page: page=%+v err=%v", page, err)
	}
}

func TestMatrixOfAnotherWeekIsNotUsedOrSaved(t *testing.T) {
	m := threeAIMatrix()
	m.Window.ToWeek = "2026-12-27"
	svc, _, store := newService(t, &fakeSource{matrix: m}, 10)
	page, _ := svc.Category(context.Background(), "vacuums")
	if len(page.Agreement) != 0 || len(store.matrices) != 0 {
		t.Fatalf("agreement=%v stored=%d", page.Agreement, len(store.matrices))
	}
}

func TestMatrixFetchIsPartOfTheBudget(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix()}
	svc, _, _ := newService(t, src, 0)
	svc.Category(context.Background(), "vacuums")
	if src.matrices.Load() != 0 {
		t.Fatal("no budget, no matrix call")
	}
}

func TestStoredMatricesNeverCallTheSource(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix()}
	svc, _, store := newService(t, src, 10)
	raw, _ := json.Marshal(threeAIMatrix())
	store.matrices["vacuums"] = raw

	got := svc.StoredMatrices(context.Background(), []string{"vacuums", "major"})
	if len(got) != 1 || len(got["vacuums"].Rows) != 2 || src.matrices.Load() != 0 {
		t.Fatalf("got %d matrices, source calls %d; only the stored one, and no call", len(got), src.matrices.Load())
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWarmFetchesOnlyWhatIsMissingAndOnlyOnce(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix()}
	svc, _, store := newService(t, src, 50)
	raw, _ := json.Marshal(threeAIMatrix())
	store.matrices["vacuums"] = raw // already stored

	svc.Warm([]string{"vacuums", "major", "phone"})
	waitFor(t, "two matrices", func() bool { return src.matrices.Load() == 2 })
	svc.Warm([]string{"vacuums", "major", "phone"})
	time.Sleep(100 * time.Millisecond)
	if n := src.matrices.Load(); n != 2 {
		t.Fatalf("%d fetches; a stored matrix costs nothing and a second warm finds everything stored", n)
	}
}

func TestWarmTriesAgainWhatTheSourceRefusedForTheMinute(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix(), matrixErr: &ranking.LimitError{RetryAfter: time.Second}}
	svc, _, store := newService(t, src, 50)
	svc.Warm([]string{"major"})
	waitFor(t, "the first refused call", func() bool { return src.matrices.Load() >= 1 })
	src.mu.Lock()
	src.matrixErr = nil // the minute is over
	src.mu.Unlock()
	waitFor(t, "the matrix to be stored on the second round", func() bool {
		store.mu.Lock()
		defer store.mu.Unlock()
		return len(store.matrices) == 1
	})
}

func TestASecondWarmWhileOneIsRunningDoesNothing(t *testing.T) {
	gate := make(chan struct{})
	src := &fakeSource{matrix: threeAIMatrix(), matrixGate: gate}
	svc, _, _ := newService(t, src, 50)
	svc.Warm([]string{"major"})
	waitFor(t, "the warm to start", func() bool { return src.matrices.Load() == 1 })
	svc.Warm([]string{"phone"}) // ignored: one is running
	close(gate)
	time.Sleep(100 * time.Millisecond)
	if n := src.matrices.Load(); n != 1 {
		t.Fatalf("%d matrix calls; the second warm must not start while one runs", n)
	}
}

func TestWarmStaysWithinTheBudget(t *testing.T) {
	src := &fakeSource{matrix: threeAIMatrix()}
	svc, _, _ := newService(t, src, 1)
	svc.Warm([]string{"a", "b", "c", "d"})
	time.Sleep(200 * time.Millisecond)
	if n := src.matrices.Load(); n != 1 {
		t.Fatalf("%d fetches with a budget of 1", n)
	}
}

// topics ---------------------------------------------------------------

func petCategories() []ranking.CategoryRef {
	return []ranking.CategoryRef{
		{Key: "products-pets", Name: "반려동물 용품", Level: 2, Brands: 500},
		{Key: "products-pets-food", Name: "고양이 사료 및 간식", Level: 3, Brands: 400, Parent: "products-pets"},
		{Key: "products-pets-toys", Name: "반려동물 장난감", Level: 3, Brands: 300, Parent: "products-pets"},
		{Key: "products-pets-tech", Name: "반려동물 기기", Level: 3, Brands: 200, Parent: "products-pets"},
		{Key: "products-pets-grooming", Name: "반려동물 미용용품", Level: 3, Brands: 200, Parent: "products-pets"},
		{Key: "services-pets-grooming", Name: "반려동물 미용", Level: 3, Brands: 200}, // a service, never a thing to buy
	}
}

func newTopicService(t *testing.T, src *fakeSource) (*Service, *holder) {
	t.Helper()
	svc, h, _ := newService(t, src, 50)
	h.s.Directory = directory.New(petCategories(), nil)
	src.rankWeek = week
	src.rankBody = rankingJSON("반려동물", "로얄캐닌", "고양이는 처음", "펫프렌즈")
	return svc, h
}

func TestSearchOffersATopicMadeFromTheCategoriesAWordFinds(t *testing.T) {
	src := &fakeSource{}
	svc, _ := newTopicService(t, src)
	res, _ := svc.Search(context.Background(), "반려동물")
	if res.Topic == nil || res.Topic.Word != "반려동물" || res.Topic.Items < situation.MinTopicItems {
		t.Fatalf("topic = %+v", res.Topic)
	}
	for _, n := range res.Topic.Names {
		if n == "반려동물 미용" {
			t.Fatalf("a service is not something to buy: %v", res.Topic.Names)
		}
	}
	if src.questions.Load() != 0 {
		t.Fatalf("a topic from local names must not spend a call, got %d", src.questions.Load())
	}
}

func TestSearchFindsTheTopicInsideAQuestionWithoutAskingForEveryWord(t *testing.T) {
	src := &fakeSource{}
	svc, _ := newTopicService(t, src)
	res, _ := svc.Search(context.Background(), "반려동물 키우는데 필요한 것")
	if res.Topic == nil || res.Topic.Word != "반려동물" {
		t.Fatalf("topic = %+v", res.Topic)
	}
	if n := src.questions.Load(); n != 1 {
		t.Fatalf("source asked %d times; only the whole sentence may be asked, once", n)
	}
}

func TestSearchOffersNoTopicWhenASituationFitsOrTooFewCategoriesDo(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	if res, _ := svc.Search(context.Background(), "자취"); res.Topic != nil || len(res.Situations) != 1 {
		t.Fatalf("a written situation comes first: %+v", res)
	}
	// One category is not a good checklist, but it is better than nothing: it is offered as the nearest.
	if res, _ := svc.Search(context.Background(), "고양이"); res.Topic == nil || res.Topic.Basis != situation.BasisNearest {
		t.Fatalf("a lone category should be offered as the nearest: %+v", res.Topic)
	}
}

func TestTopicFetchesTheMissingRankingsOnceAndThenServesThemFree(t *testing.T) {
	src := &fakeSource{}
	svc, _ := newTopicService(t, src)
	_, res, err := svc.Topic(context.Background(), "반려동물")
	if err != nil || !res.Topic || res.Name != "반려동물" || len(res.Items) < situation.MinTopicItems {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if res.Found != len(res.Items) {
		t.Fatalf("found %d of %d items", res.Found, len(res.Items))
	}
	first := src.rankings.Load()
	if int(first) != len(res.Items) {
		t.Fatalf("%d fetches for %d items", first, len(res.Items))
	}
	if _, _, err := svc.Topic(context.Background(), "반려동물"); err != nil || src.rankings.Load() != first {
		t.Fatalf("the second time must cost nothing, fetches %d -> %d (%v)", first, src.rankings.Load(), err)
	}
}

func TestTopicWithTooFewCategoriesIsTheNearestAndNothingFoundIsNotFound(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	sit, res, err := svc.Topic(context.Background(), "고양이")
	if err != nil || sit.Basis != situation.BasisNearest || len(sit.Items) == 0 || !res.Topic {
		t.Fatalf("sit=%+v err=%v; want the nearest categories", sit, err)
	}
	svc.Questions = fixedIndex{petQuestions()}
	if _, _, err := svc.Topic(context.Background(), "zzzzqq"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound for text that shares nothing", err)
	}
}

func TestTopicStopsFetchingWhenTheBudgetIsGone(t *testing.T) {
	src := &fakeSource{}
	svc, h := newTopicService(t, src)
	svc.Budget = NewBudget(1, time.Now) // one call left
	_ = h
	_, res, err := svc.Topic(context.Background(), "반려동물")
	if err != nil || res.Found != 1 || int(src.rankings.Load()) != 1 {
		t.Fatalf("res.Found=%d fetches=%d err=%v; the list must still show, with what could be fetched", res.Found, src.rankings.Load(), err)
	}
}

// questions ------------------------------------------------------------

type fixedIndex struct{ ix *questions.Index }

func (f fixedIndex) Index() *questions.Index { return f.ix }

// petQuestions is a small index where the word 입양 was asked about in four categories.
func petQuestions() *questions.Index {
	cats := []questions.Category{
		{Key: "products-pets-food", Name: "고양이 사료 및 간식", Questions: []string{"고양이 입양 첫 사료 추천", "새끼 사료"}},
		{Key: "products-pets-toys", Name: "반려동물 장난감", Questions: []string{"입양 선물 장난감"}},
		{Key: "products-pets-tech", Name: "반려동물 기기", Questions: []string{"입양 전에 사 둘 급식기"}},
		{Key: "products-pets-grooming", Name: "반려동물 미용용품", Questions: []string{"입양하고 처음 쓰는 빗"}},
		{Key: "dyson-only", Name: "청소기", Questions: []string{"Dyson 추천"}},
	}
	for i := 0; i < 40; i++ {
		cats = append(cats, questions.Category{Key: "filler", Name: "기타", Questions: []string{"기타 제품 " + string(rune('가'+i)) + " 추천해 줘", "가성비 좋은 제품은"}})
	}
	return questions.New(cats)
}

func TestSearchFindsATopicThroughTheQuestionsWithoutASourceCall(t *testing.T) {
	src := &fakeSource{}
	svc, _ := newTopicService(t, src)
	svc.Questions = fixedIndex{petQuestions()}

	res, _ := svc.Search(context.Background(), "입양 준비")
	if res.Topic == nil || res.Topic.Basis != situation.BasisQuestions || res.Topic.Items < situation.MinTopicItems {
		t.Fatalf("topic = %+v; want a topic found through the questions", res.Topic)
	}
	for _, n := range res.Topic.Names {
		if n == "청소기" {
			t.Fatalf("a category that was never asked about the word is not in it: %v", res.Topic.Names)
		}
	}
	// The sentence found nothing by name, so the source is asked about the whole sentence once (as before),
	// but the questions need no call of their own.
	if n := src.questions.Load(); n > 1 {
		t.Fatalf("the source was asked %d times", n)
	}
}

func TestTopicEndpointUsesTheSameQuestionsAndSaysHowItWasFound(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	svc.Questions = fixedIndex{petQuestions()}
	sit, res, err := svc.Topic(context.Background(), "입양 준비")
	if err != nil || sit.Basis != situation.BasisQuestions || res.Basis != situation.BasisQuestions || !res.Topic {
		t.Fatalf("sit=%+v res=%+v err=%v", sit, res, err)
	}
}

func TestAQuestionsTopicIsNotMadeForABrandName(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	svc.Questions = fixedIndex{petQuestions()}
	// "Dyson" is a brand of the snapshot; it matches questions only because brands are named in them.
	if res, _ := svc.Search(context.Background(), "Dyson"); res.Topic != nil {
		t.Fatalf("a brand is not a topic: %+v", res.Topic)
	}
}

func TestSearchWorksWithoutAnyQuestionsDownloaded(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	for name, q := range map[string]QuestionIndex{"none": nil, "empty": fixedIndex{nil}, "tiny": fixedIndex{questions.New(nil)}} {
		svc.Questions = q
		if res, err := svc.Search(context.Background(), "입양 준비"); err != nil || res.Topic != nil {
			t.Errorf("%s: topic=%+v err=%v; with no questions the search falls back as before", name, res.Topic, err)
		}
	}
}

func TestATopicIsTitledWithAllTheWordsKeptAndOpensFromTheOriginalQuery(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	svc.Questions = fixedIndex{petQuestions()}

	res, _ := svc.Search(context.Background(), "입양 반려동물 준비")
	if res.Topic == nil || res.Topic.Word != "입양 반려동물" {
		t.Fatalf("topic = %+v; the title keeps the words that mean something, not only the first", res.Topic)
	}
	// The card opens the checklist with the same query, so both come to the same answer.
	_, got, err := svc.Topic(context.Background(), res.Query)
	if err != nil || got.Name != res.Topic.Word || len(got.Items) != res.Topic.Items {
		t.Fatalf("checklist = %q with %d items, err %v; want the card's %q with %d", got.Name, len(got.Items), err, res.Topic.Word, res.Topic.Items)
	}
}

func TestAWordThatMatchesBrandsAndCategoriesStillGetsTheNearestChecklist(t *testing.T) {
	svc, h := newTopicService(t, &fakeSource{})
	h.s.Matcher = match.New([]match.Brand{{ID: "고양이집사", Name: "고양이집사"}}, nil)
	res, _ := svc.Search(context.Background(), "고양이")
	if len(res.Brands) == 0 {
		t.Fatalf("the fixture should match a brand: %+v", res)
	}
	if res.Topic == nil || res.Topic.Basis != situation.BasisNearest {
		t.Fatalf("a word that names categories gets a checklist even when a brand matches: %+v", res.Topic)
	}
	// A brand with no category behind it is still not a topic.
	h.s.Matcher = match.New([]match.Brand{{ID: "쿠쿠전자", Name: "쿠쿠전자"}}, nil)
	if res, _ := svc.Search(context.Background(), "쿠쿠전자"); res.Topic != nil {
		t.Fatalf("a brand alone is not a topic: %+v", res.Topic)
	}
}

func TestAskedGivesTheStoredQuestionsOfEachCategoryAndNothingWithoutThem(t *testing.T) {
	svc, _ := newTopicService(t, &fakeSource{})
	if got := svc.Asked([]string{"products-pets-food"}, 1); len(got) != 0 {
		t.Fatalf("no questions downloaded yet: %v", got)
	}
	svc.Questions = fixedIndex{petQuestions()}
	got := svc.Asked([]string{"products-pets-food", "unknown"}, 1)
	if len(got["products-pets-food"]) != 1 || len(got["unknown"]) != 0 {
		t.Fatalf("asked = %v", got)
	}
}

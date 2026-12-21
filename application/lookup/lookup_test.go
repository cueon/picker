package lookup

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"picklist/application/snapshot"
	"picklist/domain/directory"
	"picklist/domain/ranking"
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

type fakeStore struct{ saved map[string]string }

func (s *fakeStore) SaveRaw(_ context.Context, _ int64, key string, payload []byte) error {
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
	store := &fakeStore{saved: map[string]string{}}
	svc := &Service{
		Source: src, Store: store, States: h, Reloader: &reloader{h: h, store: store, cats: collected},
		Budget: NewBudget(budget, time.Now), Log: quiet,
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

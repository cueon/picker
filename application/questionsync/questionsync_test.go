package questionsync

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"picker/application/snapshot"
	"picker/domain/directory"
	"picker/domain/ranking"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type fakeSource struct {
	mu     sync.Mutex
	calls  []string
	answer map[string][]string
	errs   map[string][]error // per key, one error per call, then success
}

func (f *fakeSource) Questions(_ context.Context, key string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, key)
	if es := f.errs[key]; len(es) > 0 {
		f.errs[key] = es[1:]
		if es[0] != nil {
			return nil, es[0]
		}
	}
	return f.answer[key], nil
}

type fakeStore struct {
	mu   sync.Mutex
	data map[string]Stored
}

func (s *fakeStore) SaveQuestions(_ context.Context, key string, qs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = Stored{Questions: qs, FetchedAt: time.Now()}
	return nil
}

func (s *fakeStore) AllQuestions(context.Context) (map[string]Stored, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Stored{}
	for k, v := range s.data {
		out[k] = v
	}
	return out, nil
}

type fixed struct{ st *snapshot.State }

func (f fixed) Current() *snapshot.State { return f.st }

func state() *snapshot.State {
	cats := []ranking.CategoryRef{
		{Key: "products-baby-strollers", Name: "유모차 및 카시트", Level: 3, Brands: 300},
		{Key: "products-pets-food", Name: "고양이 사료 및 간식", Level: 3, Brands: 300},
		{Key: "products-pets-toys", Name: "반려동물 장난감", Level: 3, Brands: 300},
		{Key: "services-moving", Name: "이사 및 물류", Level: 3, Brands: 300}, // a service
		{Key: "products-unranked", Name: "순위 없음", Level: 3, Brands: 0},   // nothing ranked
	}
	st, _ := snapshot.NewState("2026-12-20", nil, nil)
	st.Directory = directory.New(cats, nil)
	return st
}

func newSyncer(src *fakeSource, store *fakeStore) *Syncer {
	return &Syncer{Source: src, Store: store, States: fixed{state()}, Log: quiet, MaxAge: 30 * 24 * time.Hour}
}

func TestSyncDownloadsOnlyProductCategoriesThatAreMissing(t *testing.T) {
	src := &fakeSource{answer: map[string][]string{
		"products-baby-strollers": {"신생아 카시트 추천해 줘"},
		"products-pets-food":      {"고양이 사료 추천"},
		"products-pets-toys":      {"고양이 장난감"},
	}}
	store := &fakeStore{data: map[string]Stored{"products-pets-toys": {Questions: []string{"고양이 장난감"}, FetchedAt: time.Now()}}}
	s := newSyncer(src, store)

	n, err := s.Sync(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("fetched %d, err %v; want the two that were not stored", n, err)
	}
	for _, k := range src.calls {
		if k == "services-moving" || k == "products-unranked" || k == "products-pets-toys" {
			t.Fatalf("%s must not be downloaded: %v", k, src.calls)
		}
	}
	if s.Index() == nil || s.Index().Len() != 3 {
		t.Fatalf("index has %v categories, want the three product categories", s.Index())
	}

	// A second run has nothing to do.
	src.calls = nil
	if n, _ := s.Sync(context.Background()); n != 0 || len(src.calls) != 0 {
		t.Fatalf("second run fetched %d (%v)", n, src.calls)
	}
}

func TestSyncFetchesAgainWhatIsOldAndTheOldestFirst(t *testing.T) {
	now := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	src := &fakeSource{answer: map[string][]string{}}
	store := &fakeStore{data: map[string]Stored{
		"products-baby-strollers": {FetchedAt: now.Add(-60 * 24 * time.Hour)}, // 60 days old
		"products-pets-food":      {FetchedAt: now.Add(-90 * 24 * time.Hour)}, // 90 days old
		"products-pets-toys":      {FetchedAt: now.Add(-1 * 24 * time.Hour)},  // fresh
	}}
	s := newSyncer(src, store)
	s.Now = func() time.Time { return now }

	n, _ := s.Sync(context.Background())
	if n != 2 || len(src.calls) != 2 || src.calls[0] != "products-pets-food" {
		t.Fatalf("fetched %d, calls %v; want the two old ones, the oldest first", n, src.calls)
	}
}

func TestSyncStopsAtOnceWhenTheQuotaIsGoneAndKeepsWhatItHad(t *testing.T) {
	src := &fakeSource{
		answer: map[string][]string{"products-baby-strollers": {"신생아 유모차"}},
		errs:   map[string][]error{"products-pets-food": {&ranking.LimitError{Quota: true}}},
	}
	store := &fakeStore{data: map[string]Stored{}}
	s := newSyncer(src, store)

	n, err := s.Sync(context.Background())
	if err != nil || n != 1 || len(src.calls) != 2 {
		t.Fatalf("fetched %d, calls %v, err %v; want the first saved and then a stop", n, src.calls, err)
	}
	if _, ok := store.data["products-baby-strollers"]; !ok {
		t.Fatal("what was downloaded before the stop is kept")
	}
	if s.Index() == nil || s.Index().Len() != 1 {
		t.Fatalf("index = %v", s.Index())
	}
}

func TestSyncWaitsOutAPerMinuteLimitAndTriesOnce(t *testing.T) {
	src := &fakeSource{
		answer: map[string][]string{"products-baby-strollers": {"신생아 유모차"}, "products-pets-food": {"고양이"}, "products-pets-toys": {"장난감"}},
		errs: map[string][]error{
			"products-baby-strollers": {&ranking.LimitError{RetryAfter: 10 * time.Millisecond}}, // refused once, then fine
			"products-pets-food":      {errors.New("boom"), nil},                                // an ordinary error is skipped
		},
	}
	store := &fakeStore{data: map[string]Stored{}}
	s := newSyncer(src, store)

	n, _ := s.Sync(context.Background())
	if n != 2 {
		t.Fatalf("fetched %d (calls %v); want the stroller (after the wait) and the toys, with the failing one skipped", n, src.calls)
	}
	if _, ok := store.data["products-pets-food"]; ok {
		t.Fatal("a category whose download failed is not saved, so the next run tries it again")
	}
}

func TestSyncHonoursTheCapPerRun(t *testing.T) {
	src := &fakeSource{answer: map[string][]string{}}
	s := newSyncer(src, &fakeStore{data: map[string]Stored{}})
	s.MaxPerRun = 2
	if n, _ := s.Sync(context.Background()); n != 2 {
		t.Fatalf("fetched %d, want the cap of 2", n)
	}
}

func TestSyncStopsWhenTheContextEnds(t *testing.T) {
	src := &fakeSource{answer: map[string][]string{}}
	s := newSyncer(src, &fakeStore{data: map[string]Stored{}})
	s.Gap = time.Hour // would wait for ever between calls
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	n, err := s.Sync(ctx)
	if n != 0 || err == nil || time.Since(start) > time.Second {
		t.Fatalf("n=%d err=%v after %v; the gap must be interrupted by the context", n, err, time.Since(start))
	}
}

func TestLoadBuildsTheIndexFromWhatIsStoredWithoutCallingTheSource(t *testing.T) {
	src := &fakeSource{}
	store := &fakeStore{data: map[string]Stored{"products-baby-strollers": {Questions: []string{"신생아 카시트"}, FetchedAt: time.Now()}}}
	s := newSyncer(src, store)
	if s.Index() != nil {
		t.Fatal("no index before the first load")
	}
	if err := s.Load(context.Background()); err != nil || s.Index() == nil || s.Index().Len() != 1 || len(src.calls) != 0 {
		t.Fatalf("index=%v calls=%v err=%v", s.Index(), src.calls, err)
	}
}

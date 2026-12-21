package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"picklist/domain/ranking"
	"picklist/domain/situation"
)

type fakeSource struct {
	calls   map[string]int
	failure map[string][]error // errors to return, in order, before succeeding
	listErr error              // returned by CategoryList
}

func (f *fakeSource) CategoryList(context.Context) ([]byte, error) {
	f.calls["<list>"]++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return []byte(`{"categories":[]}`), nil
}

func (f *fakeSource) Rankings(_ context.Context, slug string) (ranking.Category, []byte, error) {
	f.calls[slug]++
	if errs := f.failure[slug]; len(errs) > 0 {
		f.failure[slug] = errs[1:]
		return ranking.Category{}, nil, errs[0]
	}
	return ranking.Category{Name: slug}, []byte(`{"category":"` + slug + `"}`), nil
}

type fakeStore struct {
	saved      map[string]bool
	finished   int
	categories int // category lists saved
}

func (s *fakeStore) SaveCategories(context.Context, int64, []byte) error {
	s.categories++
	return nil
}

func (s *fakeStore) OpenSnapshot(context.Context, string) (int64, error) { return 1, nil }
func (s *fakeStore) Collected(context.Context, int64) (map[string]bool, error) {
	out := map[string]bool{}
	for k := range s.saved {
		out[k] = true
	}
	return out, nil
}
func (s *fakeStore) SaveRaw(_ context.Context, _ int64, slug string, _ []byte) error {
	s.saved[slug] = true
	return nil
}
func (s *fakeStore) FinishSnapshot(_ context.Context, _ int64, n int) error {
	s.finished = n
	return nil
}

func newCollector(src Source, st Store) *Collector {
	return &Collector{Source: src, Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestRunSavesEveryCategory(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "2026-W51", []string{"a", "b", "c"}); err != nil {
		t.Fatal(err)
	}
	if len(st.saved) != 3 || st.finished != 3 {
		t.Fatalf("saved=%d finished=%d", len(st.saved), st.finished)
	}
}

func TestRunResumesWithoutRefetching(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}}
	st := &fakeStore{saved: map[string]bool{"a": true, "b": true}}
	if _, err := newCollector(src, st).Run(context.Background(), "2026-W51", []string{"a", "b", "c"}); err != nil {
		t.Fatal(err)
	}
	if src.calls["a"] != 0 || src.calls["b"] != 0 || src.calls["c"] != 1 {
		t.Fatalf("already saved categories must not be fetched again: %v", src.calls)
	}
}

func TestRateLimitRetriesOnce(t *testing.T) {
	src := &fakeSource{
		calls:   map[string]int{},
		failure: map[string][]error{"a": {ranking.ErrRateLimited}},
	}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if src.calls["a"] != 2 || !st.saved["a"] {
		t.Fatalf("calls=%d saved=%v", src.calls["a"], st.saved)
	}
}

func TestRateLimitWaitsForRetryAfter(t *testing.T) {
	src := &fakeSource{
		calls:   map[string]int{},
		failure: map[string][]error{"a": {&ranking.LimitError{RetryAfter: 20 * time.Millisecond}}},
	}
	st := &fakeStore{saved: map[string]bool{}}
	c := newCollector(src, st)
	c.Backoff = time.Hour // would hang the test if Retry-After were ignored
	start := time.Now()
	if _, err := c.Run(context.Background(), "w", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if src.calls["a"] != 2 || time.Since(start) < 20*time.Millisecond {
		t.Fatalf("calls=%d elapsed=%s", src.calls["a"], time.Since(start))
	}
}

func TestQuotaExceededStopsTheRun(t *testing.T) {
	src := &fakeSource{
		calls:   map[string]int{},
		failure: map[string][]error{"b": {&ranking.LimitError{Quota: true, RetryAfter: time.Hour}}},
	}
	st := &fakeStore{saved: map[string]bool{}}
	_, err := newCollector(src, st).Run(context.Background(), "w", []string{"a", "b", "c"})
	if !errors.Is(err, ranking.ErrQuotaExceeded) {
		t.Fatalf("want quota error, got %v", err)
	}
	if src.calls["b"] != 1 || src.calls["c"] != 0 || st.finished != 0 || !st.saved["a"] {
		t.Fatalf("must stop at the first quota refusal and keep what was saved: calls=%v saved=%v finished=%d", src.calls, st.saved, st.finished)
	}
}

func TestFailedCategoryGetsASecondPass(t *testing.T) {
	src := &fakeSource{
		calls:   map[string]int{},
		failure: map[string][]error{"b": {errors.New("boom")}}, // fails once, then works
	}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", []string{"a", "b", "c"}); err != nil {
		t.Fatal(err)
	}
	if len(st.saved) != 3 || src.calls["b"] != 2 || st.finished != 3 {
		t.Fatalf("saved=%v calls=%v finished=%d", st.saved, src.calls, st.finished)
	}
}

func TestSnapshotFinishesAtMinCoverage(t *testing.T) {
	slugs := make([]string, 10)
	for i := range slugs {
		slugs[i] = string(rune('a' + i))
	}
	always := []error{errors.New("x"), errors.New("x")} // fails in both passes
	src := &fakeSource{calls: map[string]int{}, failure: map[string][]error{"a": always}}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", slugs); err != nil {
		t.Fatalf("9 of 10 meets the default 90%%: %v", err)
	}
	if st.finished != 9 {
		t.Fatalf("finished = %d, want 9", st.finished)
	}

	src = &fakeSource{calls: map[string]int{}, failure: map[string][]error{"a": always, "b": always}}
	st = &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", slugs); err == nil || st.finished != 0 {
		t.Fatalf("8 of 10 must leave the snapshot open: err=%v finished=%d", err, st.finished)
	}
}

func TestRunFailsWhenNothingCollected(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, failure: map[string][]error{"a": {errors.New("x"), errors.New("x")}}}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", []string{"a"}); err == nil {
		t.Fatal("a run that saved nothing must not finish the snapshot")
	}
	if st.finished != 0 {
		t.Fatal("snapshot must stay unfinished so the previous one keeps serving")
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}}
	st := &fakeStore{saved: map[string]bool{}}
	c := newCollector(src, st)
	c.Interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Run(ctx, "w", []string{"a", "b"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestWeek(t *testing.T) {
	if got := Week(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)); got != "2026-W51" {
		t.Fatalf("Week = %q", got)
	}
}

func TestSituationSlugsDedupesAndAppendsExtra(t *testing.T) {
	situations := []situation.Situation{
		{Items: []situation.SituationItem{{Category: "a"}, {Category: "b"}}},
		{Items: []situation.SituationItem{{Category: "b"}, {Category: "c"}, {Category: ""}}},
	}
	got := SituationSlugs(situations, []string{"c", "d"})
	if want := "a b c d"; strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestRunSavesTheCategoryListOnce(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "2026-12-20", []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if st.categories != 1 || src.calls["<list>"] != 1 {
		t.Fatalf("category list saved %d times, fetched %d times; want once", st.categories, src.calls["<list>"])
	}
}

func TestRunGoesOnWhenTheCategoryListFails(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, listErr: errors.New("boom")}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "2026-12-20", []string{"a", "b"}); err != nil {
		t.Fatalf("search is optional, the rankings must still be collected: %v", err)
	}
	if len(st.saved) != 2 || st.categories != 0 {
		t.Fatalf("saved=%d lists=%d", len(st.saved), st.categories)
	}
}

func TestRunStopsWhenTheQuotaIsGoneAtTheCategoryList(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, listErr: &ranking.LimitError{Quota: true, RetryAfter: time.Hour}}
	st := &fakeStore{saved: map[string]bool{}}
	_, err := newCollector(src, st).Run(context.Background(), "2026-12-20", []string{"a"})
	if !errors.Is(err, ranking.ErrQuotaExceeded) || src.calls["a"] != 0 {
		t.Fatalf("err=%v calls=%v; no ranking may be asked once the quota is gone", err, src.calls)
	}
}

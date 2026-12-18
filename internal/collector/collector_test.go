package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"picklist/internal/genrank"
)

type fakeSource struct {
	calls   map[string]int
	failure map[string][]error // errors to return, in order, before succeeding
}

func (f *fakeSource) Rankings(_ context.Context, slug string) (genrank.CategoryRankings, []byte, error) {
	f.calls[slug]++
	if errs := f.failure[slug]; len(errs) > 0 {
		f.failure[slug] = errs[1:]
		return genrank.CategoryRankings{}, nil, errs[0]
	}
	return genrank.CategoryRankings{Category: slug}, []byte(`{"category":"` + slug + `"}`), nil
}

type fakeStore struct {
	saved    map[string]bool
	finished int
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
		failure: map[string][]error{"a": {genrank.ErrRateLimited}},
	}
	st := &fakeStore{saved: map[string]bool{}}
	if _, err := newCollector(src, st).Run(context.Background(), "w", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if src.calls["a"] != 2 || !st.saved["a"] {
		t.Fatalf("calls=%d saved=%v", src.calls["a"], st.saved)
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

type fakeLister struct {
	cats []genrank.Category
	err  error
}

func (f fakeLister) Categories(context.Context) ([]genrank.Category, error) { return f.cats, f.err }

func TestResolveSlugsPrefersAPIList(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	got := ResolveSlugs(context.Background(), fakeLister{cats: []genrank.Category{{Slug: "a"}, {Slug: "b"}}}, []string{"x"}, log)
	if len(got) != 2 || got[0] != "a" {
		t.Fatalf("got %v", got)
	}
}

func TestResolveSlugsFallsBackToFile(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	got := ResolveSlugs(context.Background(), fakeLister{err: errors.New("404")}, []string{"x", "y"}, log)
	if len(got) != 2 || got[0] != "x" {
		t.Fatalf("got %v", got)
	}
}

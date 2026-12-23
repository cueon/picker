package snapshot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"picker/domain/match"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

const ott = `{"category":"영상 스트리밍 앱","rankings":[{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"}]}`

type fakeSource struct {
	info     Info
	ok       bool
	payloads map[string][]byte
	err      error

	categories    []byte // the stored category list, when set
	categoriesErr error
}

func (f *fakeSource) LatestDone(context.Context) (Info, bool, error) { return f.info, f.ok, f.err }
func (f *fakeSource) Categories(context.Context, int64) ([]byte, bool, error) {
	return f.categories, f.categories != nil, f.categoriesErr
}
func (f *fakeSource) Payloads(context.Context, int64) (map[string][]byte, error) {
	return f.payloads, nil
}
func (f *fakeSource) Collected(context.Context, int64) (map[string]bool, error) {
	have := map[string]bool{}
	for slug := range f.payloads {
		have[slug] = true
	}
	return have, nil
}

type fakeRunner struct {
	calls int
	week  string
	slugs []string
	err   error
	after func() // simulates the collector finishing a snapshot

	listCalls int
	listErr   error
	afterList func() // simulates the category list being stored
}

func (r *fakeRunner) SaveCategoryList(context.Context, int64) error {
	r.listCalls++
	if r.listErr == nil && r.afterList != nil {
		r.afterList()
	}
	return r.listErr
}

func (r *fakeRunner) Run(_ context.Context, week string, slugs []string) (int64, error) {
	r.calls++
	r.week, r.slugs = week, slugs
	if r.err == nil && r.after != nil {
		r.after()
	}
	return 1, r.err
}

func newRefresher(src *fakeSource, run *fakeRunner, slugs ...string) *Refresher {
	return &Refresher{
		Source: src, Holder: &Holder{}, Runner: run, Log: quiet,
		Slugs: func(context.Context) []string { return slugs },
		Now:   func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) }, // 2026-W51
	}
}

func TestNewStateSkipsUnparsablePayload(t *testing.T) {
	s, skipped := NewState("w", map[string][]byte{"bad": []byte("x"), "ok": []byte(ott)}, nil)
	if len(skipped) != 1 || s.Index.Len() != 2 || s.Week != "w" {
		t.Fatalf("skipped=%v brands=%d", skipped, s.Index.Len())
	}
}

func TestNewStateAppliesAliases(t *testing.T) {
	aliases := match.NewAliases(map[string][]string{"넷플릭스": {"Netflix"}})
	s, _ := NewState("w", map[string][]byte{"a": []byte(ott)}, aliases)
	if got := s.Matcher.Find("netflix"); got.Kind != match.Alias {
		t.Fatalf("alias must resolve through the state's matcher, got %+v", got)
	}
}

func TestReloadWithoutSnapshotLeavesHolderEmpty(t *testing.T) {
	r := newRefresher(&fakeSource{}, &fakeRunner{})
	if err := r.Reload(context.Background()); err != nil || r.Holder.Current() != nil {
		t.Fatalf("err=%v state=%v", err, r.Holder.Current())
	}
}

func TestReloadServesStoredSnapshot(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}}
	r := newRefresher(src, &fakeRunner{})
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := r.Holder.Current(); s == nil || s.Week != "2026-W50" || s.Index.Len() != 2 {
		t.Fatalf("state = %+v", s)
	}
}

func TestCheckSkipsWhenThisWeekIsCollected(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true, payloads: map[string][]byte{"a": []byte(ott)}}
	run := &fakeRunner{}
	newRefresher(src, run, "a").Check(context.Background())
	if run.calls != 0 {
		t.Fatal("a finished snapshot for this week must not be collected again")
	}
}

func TestCheckCollectsWhenWeekChangedAndReloads(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}}
	run := &fakeRunner{after: func() { src.info = Info{ID: 2, Week: "2026-W51"} }}
	r := newRefresher(src, run, "ott", "movie")
	r.Check(context.Background())

	if run.calls != 1 || run.week != "2026-W51" || len(run.slugs) != 2 {
		t.Fatalf("runner = %+v", run)
	}
	if s := r.Holder.Current(); s == nil || s.Week != "2026-W51" {
		t.Fatalf("the new snapshot must be served, got %+v", s)
	}
}

func TestCheckKeepsOldSnapshotWhenCollectionFails(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}}
	r := newRefresher(src, &fakeRunner{err: errors.New("api down")}, "ott")
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.Check(context.Background())
	if s := r.Holder.Current(); s == nil || s.Week != "2026-W50" {
		t.Fatalf("the previous snapshot must keep serving, got %+v", s)
	}
}

func TestCheckDoesNothingWithoutCategories(t *testing.T) {
	run := &fakeRunner{}
	newRefresher(&fakeSource{}, run).Check(context.Background())
	if run.calls != 0 {
		t.Fatal("nothing to collect must not start a run")
	}
}

func TestCheckSurvivesStorageError(t *testing.T) {
	run := &fakeRunner{}
	newRefresher(&fakeSource{err: errors.New("db down")}, run, "a").Check(context.Background())
	if run.calls != 0 {
		t.Fatal("must not collect when the stored state is unknown")
	}
}

func TestNewStateReadsRankChangesFromTheResponses(t *testing.T) {
	payload := `{"category":{"key":"ott","name_ko":"영상 스트리밍 앱"},"week_start":"2026-12-20","previous_week":"2026-12-13",
		"rankings":[{"rank":1,"name":"넷플릭스","previous_rank":2},{"rank":2,"name":"TVING","previous_rank":1},{"rank":3,"name":"왓챠"}]}`
	s, _ := NewState("2026-12-20", map[string][]byte{"ott": []byte(payload)}, nil)

	if s.PrevWeek != "2026-12-13" {
		t.Fatalf("PrevWeek = %q", s.PrevWeek)
	}
	top, _ := s.Index.Top("ott", 3)
	got := []string{string(top.Picks[0].Trend), string(top.Picks[1].Trend), string(top.Picks[2].Trend)}
	if got[0] != "up" || got[1] != "down" || got[2] != "new" || top.Picks[0].PrevRank != 2 {
		t.Fatalf("trends = %v prev = %d", got, top.Picks[0].PrevRank)
	}
}

func TestNewStateShowsNoChangesForACategoryWithNothingToCompare(t *testing.T) {
	s, _ := NewState("w", map[string][]byte{"ott": []byte(ott)}, nil) // old shape: no previous ranks
	top, _ := s.Index.Top("ott", 2)
	if s.PrevWeek != "" || top.Picks[0].Trend != "" {
		t.Fatalf("PrevWeek=%q trend=%q, want none", s.PrevWeek, top.Picks[0].Trend)
	}
}

func TestReloadBuildsSearchFromTheStoredCategoryList(t *testing.T) {
	src := &fakeSource{
		info: Info{ID: 7, Week: "2026-12-20"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)},
		categories: []byte(`{"categories":[{"key":"vacuums","name_ko":"청소기 및 로봇청소기","level":3,"brands":400,"leaders":[]}]}`),
	}
	r := newRefresher(src, &fakeRunner{})
	r.Terms = map[string][]string{"로봇": {"vacuums"}, "유령": {"gone"}}
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := r.Holder.Current()
	if s.SnapshotID != 7 {
		t.Fatalf("SnapshotID = %d", s.SnapshotID)
	}
	if hits := s.Directory.Search("청소기", 3); len(hits) != 1 || hits[0].Category.Key != "vacuums" {
		t.Fatalf("name search = %+v", hits)
	}
	if hits := s.Directory.Search("로봇", 3); len(hits) != 1 {
		t.Fatalf("term search = %+v", hits)
	}
}

func TestReloadServesEvenWithoutACategoryList(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "w"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}, categoriesErr: errors.New("db hiccup")}
	r := newRefresher(src, &fakeRunner{})
	if err := r.Reload(context.Background()); err != nil {
		t.Fatalf("search is optional: %v", err)
	}
	s := r.Holder.Current()
	if s == nil || s.Directory == nil || s.Directory.Len() != 0 {
		t.Fatalf("state = %+v, want an empty directory", s)
	}
}

func TestCheckFetchesTheMissingCategoryListForTheWeekThatIsAlreadyCollected(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}}
	run := &fakeRunner{afterList: func() {
		src.categories = []byte(`{"categories":[{"key":"vacuums","name_ko":"청소기","level":3,"brands":10}]}`)
	}}
	r := newRefresher(src, run, "ott")
	r.Check(context.Background())

	if run.calls != 0 || run.listCalls != 1 {
		t.Fatalf("collect calls=%d list calls=%d, want 0 and 1", run.calls, run.listCalls)
	}
	if s := r.Holder.Current(); s == nil || len(s.Directory.Search("청소기", 3)) != 1 {
		t.Fatalf("search must work right after the list was fetched: %+v", s)
	}
	r.Check(context.Background())
	if run.listCalls != 1 {
		t.Fatalf("once stored, the list must not be fetched again (%d calls)", run.listCalls)
	}
}

func TestCheckRetriesTheCategoryListNextTimeWhenItFails(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}}
	run := &fakeRunner{listErr: errors.New("api down")}
	r := newRefresher(src, run, "ott")
	r.Check(context.Background())
	r.Check(context.Background())
	if run.listCalls != 2 || r.Holder.Current() != nil {
		t.Fatalf("list calls=%d state=%v; a failed list must be retried and must not reload", run.listCalls, r.Holder.Current())
	}
}

func TestCheckFillsInACategoryAddedAfterThisWeekWasCollected(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}, categories: []byte(`{"categories":[]}`)}
	run := &fakeRunner{after: func() { src.payloads["movie"] = []byte(ott) }}
	r := newRefresher(src, run, "ott", "movie")
	r.Check(context.Background())

	if run.calls != 1 || len(run.slugs) != 1 || run.slugs[0] != "movie" || run.week != "2026-W51" {
		t.Fatalf("runner = %+v, want one run for the added category only", run)
	}
	if s := r.Holder.Current(); s == nil || s.Week != "2026-W51" {
		t.Fatalf("the filled-in week must be served, got %+v", s)
	}
	r.Check(context.Background())
	if run.calls != 1 {
		t.Fatalf("calls = %d, a category is not asked for again once collected", run.calls)
	}
}

func TestCheckDoesNotRetryAnAddedCategoryTheAPIRefuses(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true, payloads: map[string][]byte{"ott": []byte(ott)}, categories: []byte(`{"categories":[]}`)}
	run := &fakeRunner{err: errors.New("not found")}
	r := newRefresher(src, run, "ott", "gone")
	r.Check(context.Background())
	r.Check(context.Background())
	if run.calls != 1 {
		t.Fatalf("calls = %d, a refused category must be tried once per process", run.calls)
	}
}

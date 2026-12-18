package snapshot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"picklist/internal/match"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

const ranking = `{"category":"영상 스트리밍 앱","rankings":[{"rank":1,"name":"넷플릭스"},{"rank":2,"name":"TVING"}]}`

type fakeSource struct {
	info     Info
	ok       bool
	payloads map[string][]byte
	err      error
}

func (f *fakeSource) LatestDone(context.Context) (Info, bool, error) { return f.info, f.ok, f.err }
func (f *fakeSource) Payloads(context.Context, int64) (map[string][]byte, error) {
	return f.payloads, nil
}

type fakeRunner struct {
	calls int
	week  string
	slugs []string
	err   error
	after func() // simulates the collector finishing a snapshot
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
	s, skipped := NewState("w", map[string][]byte{"bad": []byte("x"), "ok": []byte(ranking)}, nil)
	if len(skipped) != 1 || s.Index.Len() != 2 || s.Week != "w" {
		t.Fatalf("skipped=%v brands=%d", skipped, s.Index.Len())
	}
}

func TestNewStateAppliesAliases(t *testing.T) {
	aliases := match.NewAliases(map[string][]string{"넷플릭스": {"Netflix"}})
	s, _ := NewState("w", map[string][]byte{"a": []byte(ranking)}, aliases)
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
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ranking)}}
	r := newRefresher(src, &fakeRunner{})
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := r.Holder.Current(); s == nil || s.Week != "2026-W50" || s.Index.Len() != 2 {
		t.Fatalf("state = %+v", s)
	}
}

func TestCheckSkipsWhenThisWeekIsCollected(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W51"}, ok: true}
	run := &fakeRunner{}
	newRefresher(src, run, "a").Check(context.Background())
	if run.calls != 0 {
		t.Fatal("a finished snapshot for this week must not be collected again")
	}
}

func TestCheckCollectsWhenWeekChangedAndReloads(t *testing.T) {
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ranking)}}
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
	src := &fakeSource{info: Info{ID: 1, Week: "2026-W50"}, ok: true, payloads: map[string][]byte{"ott": []byte(ranking)}}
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

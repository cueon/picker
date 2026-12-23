package abroadsync

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"picker/domain/ranking"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type fakeSource struct {
	calls []string
	quota map[string]bool
}

func (f *fakeSource) RankingsIn(_ context.Context, slug, language string, limit int) (ranking.Category, []byte, error) {
	f.calls = append(f.calls, language+":"+slug)
	if f.quota[slug] {
		return ranking.Category{}, nil, &ranking.LimitError{Quota: true}
	}
	return ranking.Category{}, []byte(`{"category":{"key":"` + slug + `","name_ja":"x"},"week_start":"2026-11-29","rankings":[{"rank":1,"name":"パナソニック"}]}`), nil
}

type fakeStore struct{ data map[string]Stored }

func (s *fakeStore) SaveAbroad(_ context.Context, lang, slug string, p []byte) error {
	s.data[lang+":"+slug] = Stored{Payload: p, FetchedAt: time.Now()}
	return nil
}

func (s *fakeStore) AllAbroad(_ context.Context, lang string) (map[string]Stored, error) {
	out := map[string]Stored{}
	for k, v := range s.data {
		if len(k) > len(lang)+1 && k[:len(lang)+1] == lang+":" {
			out[k[len(lang)+1:]] = v
		}
	}
	return out, nil
}

func newSyncer(src *fakeSource, st *fakeStore) *Syncer {
	return &Syncer{Source: src, Store: st, Language: "ja", Log: quiet, MaxAge: 7 * 24 * time.Hour,
		Slugs: func() []string { return []string{"a", "b", "c"} }}
}

func TestSyncDownloadsWhatIsMissingAndPublishesIt(t *testing.T) {
	src := &fakeSource{}
	st := &fakeStore{data: map[string]Stored{"ja:b": {Payload: []byte(`{"category":"b","rankings":[{"rank":1,"name":"x"}]}`), FetchedAt: time.Now()}}}
	s := newSyncer(src, st)

	n, err := s.Sync(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("fetched %d, err %v; want the two that were missing", n, err)
	}
	if len(s.All()) != 3 || s.All()["a"].Category.Entries[0].Name != "パナソニック" {
		t.Fatalf("published %v", s.All())
	}
	src.calls = nil
	if n, _ := s.Sync(context.Background()); n != 0 || len(src.calls) != 0 {
		t.Fatalf("second run fetched %d (%v)", n, src.calls)
	}
}

func TestSyncFetchesAgainWhatIsOld(t *testing.T) {
	now := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	src := &fakeSource{}
	st := &fakeStore{data: map[string]Stored{
		"ja:a": {Payload: []byte(`{}`), FetchedAt: now.Add(-10 * 24 * time.Hour)},
		"ja:b": {Payload: []byte(`{}`), FetchedAt: now.Add(-1 * 24 * time.Hour)},
		"ja:c": {Payload: []byte(`{}`), FetchedAt: now.Add(-30 * 24 * time.Hour)},
	}}
	s := newSyncer(src, st)
	s.Now = func() time.Time { return now }
	n, _ := s.Sync(context.Background())
	if n != 2 || src.calls[0] != "ja:c" {
		t.Fatalf("fetched %d, calls %v; want the two old ones, the oldest first", n, src.calls)
	}
}

func TestSyncStopsWhenTheQuotaIsGoneAndKeepsWhatItHad(t *testing.T) {
	src := &fakeSource{quota: map[string]bool{"b": true}}
	st := &fakeStore{data: map[string]Stored{}}
	s := newSyncer(src, st)
	n, err := s.Sync(context.Background())
	if err != nil || n != 1 || len(src.calls) != 2 {
		t.Fatalf("fetched %d, calls %v, err %v", n, src.calls, err)
	}
	if _, ok := s.All()["a"]; !ok {
		t.Error("the first answer was lost")
	}
}

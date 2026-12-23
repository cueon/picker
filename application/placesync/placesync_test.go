package placesync

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"picker/domain/place"
	"picker/domain/ranking"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type fakeSource struct {
	published map[string][]string
	asked     []string
	err       map[string]error
}

func (f *fakeSource) PublishedPlaces(context.Context) (map[string][]string, error) {
	return f.published, nil
}

func (f *fakeSource) PlaceBoard(_ context.Context, slug string, _ int) (place.Board, error) {
	f.asked = append(f.asked, slug)
	if err := f.err[slug]; err != nil {
		return place.Board{}, err
	}
	return place.Board{Slug: slug, Venues: []place.Venue{{Name: "가게 " + slug, Now: 2}}}, nil
}

type fakeStore struct{ rows map[string]Stored }

func (f *fakeStore) SavePlace(_ context.Context, region, leaf string, payload []byte) error {
	f.rows[Key(region, leaf)] = Stored{Payload: payload, FetchedAt: time.Now()}
	return nil
}
func (f *fakeStore) AllPlaces(context.Context) (map[string]Stored, error) { return f.rows, nil }

func newSyncer(src *fakeSource, st *fakeStore) *Syncer {
	return &Syncer{
		Source: src, Store: st, Log: quiet, MaxAge: 7 * 24 * time.Hour,
		Regions: func() []string { return []string{"busan", "seoul-seocho", "nowhere"} },
		Leaves:  []string{"places-cafes", "places-campsites"},
	}
}

func TestSyncAsksOnlyForPairsTheSiteShowsAndForRegionsWeKnow(t *testing.T) {
	src := &fakeSource{published: map[string][]string{
		"busan":        {"places-cafes", "places-campsites", "places-dining"},
		"seoul-seocho": {"places-cafes"},
		"jeju":         {"places-cafes"}, // published but we have no coordinates for it
	}}
	st := &fakeStore{rows: map[string]Stored{}}
	n, err := newSyncer(src, st).Sync(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v asked=%v", n, err, src.asked)
	}
	want := map[string]bool{"places-cafes--busan": true, "places-campsites--busan": true, "places-cafes--seoul-seocho": true}
	for _, q := range src.asked {
		if !want[q] {
			t.Errorf("asked %q, which is not a published pair of a known region", q)
		}
	}
}

func TestSyncKeepsWhatIsFreshAndRefreshesWhatIsOld(t *testing.T) {
	src := &fakeSource{published: map[string][]string{"busan": {"places-cafes", "places-campsites"}}}
	st := &fakeStore{rows: map[string]Stored{
		Key("busan", "places-cafes"):     {Payload: []byte(`{"venues":[]}`), FetchedAt: time.Now().Add(-time.Hour)},
		Key("busan", "places-campsites"): {Payload: []byte(`{"venues":[]}`), FetchedAt: time.Now().Add(-10 * 24 * time.Hour)},
	}}
	n, _ := newSyncer(src, st).Sync(context.Background())
	if n != 1 || len(src.asked) != 1 || src.asked[0] != "places-campsites--busan" {
		t.Fatalf("n=%d asked=%v, want only the old one", n, src.asked)
	}
}

func TestSyncStopsWhenTheQuotaIsGone(t *testing.T) {
	src := &fakeSource{
		published: map[string][]string{"busan": {"places-cafes", "places-campsites"}},
		err:       map[string]error{"places-cafes--busan": &ranking.LimitError{Quota: true}},
	}
	st := &fakeStore{rows: map[string]Stored{}}
	n, _ := newSyncer(src, st).Sync(context.Background())
	if n != 0 || len(src.asked) != 1 {
		t.Fatalf("n=%d asked=%v, want it to stop at the first refusal", n, src.asked)
	}
}

func TestSyncSkipsAFailedBoardAndGoesOn(t *testing.T) {
	src := &fakeSource{
		published: map[string][]string{"busan": {"places-cafes", "places-campsites"}},
		err:       map[string]error{"places-cafes--busan": errors.New("boom")},
	}
	st := &fakeStore{rows: map[string]Stored{}}
	n, _ := newSyncer(src, st).Sync(context.Background())
	if n != 1 {
		t.Fatalf("n=%d, want the second board still downloaded", n)
	}
}

func TestLoadServesWhatWasStored(t *testing.T) {
	st := &fakeStore{rows: map[string]Stored{
		Key("busan", "places-cafes"): {Payload: []byte(`{"slug":"places-cafes--busan","venues":[{"name":"카페","now":3}]}`), FetchedAt: time.Now()},
	}}
	s := newSyncer(&fakeSource{}, st)
	if s.All() != nil {
		t.Fatal("nothing is loaded before Load")
	}
	if err := s.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := s.All()[Key("busan", "places-cafes")]
	if e.Region != "busan" || e.Leaf != "places-cafes" || len(e.Board.Venues) != 1 || e.Board.Venues[0].Name != "카페" {
		t.Fatalf("entry = %+v", e)
	}
}

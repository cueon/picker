package store_test

import (
	"context"
	"encoding/json"
	"testing"

	"picker/application/placesync"
	"picker/infrastructure/store"
	"picker/test/testdb"
)

func open(t *testing.T) (*store.Store, context.Context) {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, testdb.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, ctx
}

func TestOpenSnapshotResumesTheRunningOne(t *testing.T) {
	s, ctx := open(t)
	a, err := s.OpenSnapshot(ctx, "2026-W51")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.OpenSnapshot(ctx, "2026-W51")
	if err != nil || a != b {
		t.Fatalf("a restart must resume snapshot %d, got %d (err=%v)", a, b, err)
	}
	c, _ := s.OpenSnapshot(ctx, "2026-W52")
	if c == a {
		t.Fatal("a new week must start a new snapshot")
	}
}

func TestSaveRawIsIdempotentAndListed(t *testing.T) {
	s, ctx := open(t)
	id, _ := s.OpenSnapshot(ctx, "2026-W51")

	if err := s.SaveRaw(ctx, id, "ott", []byte(`{"category":"old"}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveRaw(ctx, id, "ott", []byte(`{"category":"new"}`)); err != nil {
		t.Fatalf("saving the same category twice must not fail: %v", err)
	}
	done, err := s.Collected(ctx, id)
	if err != nil || len(done) != 1 || !done["ott"] {
		t.Fatalf("collected = %v err=%v", done, err)
	}
	payloads, _ := s.Payloads(ctx, id)
	var got struct{ Category string }
	if err := json.Unmarshal(payloads["ott"], &got); err != nil || got.Category != "new" {
		t.Fatalf("payload = %s", payloads["ott"])
	}
}

func TestLatestDoneIgnoresUnfinished(t *testing.T) {
	s, ctx := open(t)
	if _, ok, err := s.LatestDone(ctx); ok || err != nil {
		t.Fatalf("empty store: ok=%v err=%v", ok, err)
	}

	first, _ := s.OpenSnapshot(ctx, "2026-W50")
	if _, ok, _ := s.LatestDone(ctx); ok {
		t.Fatal("a running snapshot must not be served")
	}
	if err := s.FinishSnapshot(ctx, first, 10); err != nil {
		t.Fatal(err)
	}
	second, _ := s.OpenSnapshot(ctx, "2026-W51")

	info, ok, err := s.LatestDone(ctx)
	if err != nil || !ok || info.ID != first || info.Week != "2026-W50" {
		t.Fatalf("latest = %+v ok=%v err=%v; the unfinished %d must be skipped", info, ok, err, second)
	}

	if err := s.FinishSnapshot(ctx, second, 12); err != nil {
		t.Fatal(err)
	}
	if info, _, _ := s.LatestDone(ctx); info.ID != second {
		t.Fatalf("latest = %+v, want snapshot %d", info, second)
	}
}

func TestCategoryListIsStoredPerSnapshotAndReplaced(t *testing.T) {
	s, ctx := open(t)
	id, _ := s.OpenSnapshot(ctx, "2026-12-20")

	if _, ok, err := s.Categories(ctx, id); ok || err != nil {
		t.Fatalf("nothing stored yet: ok=%v err=%v", ok, err)
	}
	if err := s.SaveCategories(ctx, id, []byte(`{"categories":[{"key":"a"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCategories(ctx, id, []byte(`{"categories":[{"key":"b"}]}`)); err != nil {
		t.Fatalf("saving again must replace, not fail: %v", err)
	}
	raw, ok, err := s.Categories(ctx, id)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	var got struct{ Categories []struct{ Key string } }
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Categories) != 1 || got.Categories[0].Key != "b" {
		t.Fatalf("stored = %s", raw)
	}
}

func TestMatrixIsStoredPerSnapshotAndCategory(t *testing.T) {
	s, ctx := open(t)
	id, _ := s.OpenSnapshot(ctx, "2026-12-20")

	if _, ok, err := s.Matrix(ctx, id, "a"); ok || err != nil {
		t.Fatalf("nothing stored yet: ok=%v err=%v", ok, err)
	}
	if err := s.SaveMatrix(ctx, id, "a", []byte(`{"rows":[1]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMatrix(ctx, id, "a", []byte(`{"rows":[2]}`)); err != nil {
		t.Fatalf("saving again must replace, not fail: %v", err)
	}
	raw, ok, err := s.Matrix(ctx, id, "a")
	if err != nil || !ok || string(raw) != `{"rows": [2]}` {
		t.Fatalf("stored = %s ok=%v err=%v", raw, ok, err)
	}
	if _, ok, _ := s.Matrix(ctx, id, "b"); ok {
		t.Fatal("another category has its own matrix")
	}
}

func TestQuestionsAreKeptPerCategoryAndReplacedWhenSavedAgain(t *testing.T) {
	s, ctx := open(t)

	if got, err := s.AllQuestions(ctx); err != nil || len(got) != 0 {
		t.Fatalf("nothing stored yet: %v err=%v", got, err)
	}
	if err := s.SaveQuestions(ctx, "products-baby-strollers", []string{"쌍둥이 유모차 추천해 줘", "신생아 카시트"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveQuestions(ctx, "products-pets-food", []string{"고양이 사료 추천"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveQuestions(ctx, "products-pets-food", []string{"고양이 사료 추천", "강아지 간식"}); err != nil {
		t.Fatalf("saving again must replace, not fail: %v", err)
	}
	got, err := s.AllQuestions(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v err=%v", got, err)
	}
	if q := got["products-baby-strollers"].Questions; len(q) != 2 || q[1] != "신생아 카시트" {
		t.Fatalf("strollers = %v", q)
	}
	if q := got["products-pets-food"].Questions; len(q) != 2 || q[1] != "강아지 간식" {
		t.Fatalf("the second save must replace the first: %v", q)
	}
	if got["products-pets-food"].FetchedAt.IsZero() {
		t.Fatal("the time of the download is kept, so a stale copy can be refreshed")
	}
}

func TestMigrationsAreRepeatable(t *testing.T) {
	url := testdb.New(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		s, err := store.Open(ctx, url)
		if err != nil {
			t.Fatalf("open #%d: %v", i+1, err)
		}
		s.Close()
	}
}

func TestPlaceBoardsAreKeptPerRegionAndKindAndReplacedWhenSavedAgain(t *testing.T) {
	s, ctx := open(t)
	if err := s.SavePlace(ctx, "busan", "places-cafes", []byte(`{"venues":[{"name":"처음"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlace(ctx, "busan", "places-campsites", []byte(`{"venues":[]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlace(ctx, "busan", "places-cafes", []byte(`{"venues":[{"name":"나중"}]}`)); err != nil {
		t.Fatal(err)
	}
	all, err := s.AllPlaces(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("all = %v err = %v, want two rows", all, err)
	}
	var b struct {
		Venues []struct{ Name string } `json:"venues"`
	}
	if err := json.Unmarshal(all[placesync.Key("busan", "places-cafes")].Payload, &b); err != nil || b.Venues[0].Name != "나중" {
		t.Fatalf("payload = %s", all[placesync.Key("busan", "places-cafes")].Payload)
	}
}

package store_test

import (
	"context"
	"encoding/json"
	"testing"

	"picklist/infrastructure/store"
	"picklist/test/testdb"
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

func TestPreviousDoneIsTheFinishedSnapshotBefore(t *testing.T) {
	s, ctx := open(t)
	first, _ := s.OpenSnapshot(ctx, "2026-W50")
	_ = s.FinishSnapshot(ctx, first, 1)

	if _, ok, err := s.PreviousDone(ctx, first); ok || err != nil {
		t.Fatalf("the first snapshot has no previous: ok=%v err=%v", ok, err)
	}

	second, _ := s.OpenSnapshot(ctx, "2026-W51")
	_ = s.FinishSnapshot(ctx, second, 1)
	third, _ := s.OpenSnapshot(ctx, "2026-W52") // still running, must not count
	_ = third

	info, ok, err := s.PreviousDone(ctx, second)
	if err != nil || !ok || info.ID != first || info.Week != "2026-W50" {
		t.Fatalf("previous of second = %+v ok=%v err=%v, want snapshot %d", info, ok, err, first)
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

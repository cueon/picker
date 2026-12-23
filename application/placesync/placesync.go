// Package placesync keeps, for each region we know, the places the AI services
// name for each kind of place (cafes, study cafes, campsites, golf courses). It
// downloads slowly under the key's limit, refreshes about weekly, and a visitor
// never waits on it: the pages show whatever has been stored.
package placesync

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"sync/atomic"
	"time"

	"picker/domain/place"
	"picker/domain/ranking"
)

// Source downloads from GenRank.com; *genrank.Client implements it.
type Source interface {
	PlaceBoard(ctx context.Context, slug string, top int) (place.Board, error)
	PublishedPlaces(ctx context.Context) (map[string][]string, error)
}

// Stored is what is kept for one region and kind.
type Stored struct {
	Payload   []byte
	FetchedAt time.Time
}

// Store keeps the boards between runs; its keys are Key(region, leaf).
type Store interface {
	SavePlace(ctx context.Context, region, leaf string, payload []byte) error
	AllPlaces(ctx context.Context) (map[string]Stored, error)
}

// Entry is one region's board for one kind of place.
type Entry struct {
	Region, Leaf string
	Board        place.Board
	FetchedAt    time.Time
}

// Top is how many places are kept on each board.
const Top = 8

// Key joins a region and a kind of place.
func Key(region, leaf string) string { return region + "|" + leaf }

// Question is the slug of the regional question GenRank.com asks.
func Question(region, leaf string) string { return leaf + "--" + region }

type Syncer struct {
	Source  Source
	Store   Store
	Regions func() []string // the regions we have coordinates for
	Leaves  []string        // the kinds of place we show
	Log     *slog.Logger

	// Gap is the pause between two downloads; MaxAge is when one is fetched again.
	Gap    time.Duration
	MaxAge time.Duration
	Now    func() time.Time

	data atomic.Pointer[map[string]Entry]
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// All returns what is loaded, by Key; nil before the first load.
func (s *Syncer) All() map[string]Entry {
	if m := s.data.Load(); m != nil {
		return *m
	}
	return nil
}

// Load reads what is stored, without calling the source.
func (s *Syncer) Load(ctx context.Context) error {
	stored, err := s.Store.AllPlaces(ctx)
	if err != nil {
		return err
	}
	s.publish(stored)
	return nil
}

func (s *Syncer) publish(stored map[string]Stored) {
	out := map[string]Entry{}
	for key, st := range stored {
		var b place.Board
		if err := json.Unmarshal(st.Payload, &b); err != nil {
			s.Log.Warn("stored board not read", "key", key, "err", err)
			continue
		}
		region, leaf := split(key)
		out[key] = Entry{Region: region, Leaf: leaf, Board: b, FetchedAt: st.FetchedAt}
	}
	s.data.Store(&out)
}

func split(key string) (string, string) {
	for i := 0; i < len(key); i++ {
		if key[i] == '|' {
			return key[:i], key[i+1:]
		}
	}
	return key, ""
}

// Sync downloads the boards that are missing or old and returns how many. It
// asks only for pairs the public site shows, stops at once when the quota is
// gone and waits out a per-minute limit.
func (s *Syncer) Sync(ctx context.Context) (int, error) {
	stored, err := s.Store.AllPlaces(ctx)
	if err != nil {
		return 0, err
	}
	published, err := s.Source.PublishedPlaces(ctx)
	if err != nil {
		return 0, err
	}
	type job struct {
		region, leaf string
		at           time.Time
	}
	var todo []job
	for _, region := range s.Regions() {
		have := map[string]bool{}
		for _, l := range published[region] {
			have[l] = true
		}
		for _, leaf := range s.Leaves {
			if !have[leaf] {
				continue
			}
			st, ok := stored[Key(region, leaf)]
			if !ok || s.now().Sub(st.FetchedAt) > s.MaxAge {
				todo = append(todo, job{region, leaf, st.FetchedAt})
			}
		}
	}
	sort.SliceStable(todo, func(i, j int) bool { return todo[i].at.Before(todo[j].at) })

	fetched := 0
	for _, j := range todo {
		if !pause(ctx, s.Gap) {
			break
		}
		slug := Question(j.region, j.leaf)
		board, err := s.Source.PlaceBoard(ctx, slug, Top)
		var limit *ranking.LimitError
		if errors.As(err, &limit) {
			if limit.Quota {
				s.Log.Warn("source quota used up, download stopped", "fetched", fetched)
				break
			}
			wait := limit.RetryAfter
			if wait <= 0 || wait > 2*time.Minute {
				wait = 30 * time.Second
			}
			if !pause(ctx, wait) {
				break
			}
			board, err = s.Source.PlaceBoard(ctx, slug, Top)
		}
		if err != nil {
			s.Log.Warn("board not downloaded", "question", slug, "err", err)
			continue
		}
		payload, err := json.Marshal(board)
		if err != nil {
			s.Log.Warn("board not encoded", "question", slug, "err", err)
			continue
		}
		if err := s.Store.SavePlace(ctx, j.region, j.leaf, payload); err != nil {
			s.Log.Warn("board not saved", "question", slug, "err", err)
			continue
		}
		stored[Key(j.region, j.leaf)] = Stored{Payload: payload, FetchedAt: s.now()}
		fetched++
		if fetched%10 == 0 {
			s.publish(stored)
		}
	}
	s.publish(stored)
	return fetched, ctx.Err()
}

// Run loads what is stored at once, then syncs after startDelay and every `every`.
func (s *Syncer) Run(ctx context.Context, startDelay, every time.Duration) {
	if err := s.Load(ctx); err != nil {
		s.Log.Warn("stored boards not loaded", "err", err)
	}
	if !pause(ctx, startDelay) {
		return
	}
	for {
		if n, err := s.Sync(ctx); err != nil && ctx.Err() == nil {
			s.Log.Warn("download run failed", "err", err)
		} else if n > 0 {
			s.Log.Info("boards downloaded", "count", n)
		}
		if !pause(ctx, every) {
			return
		}
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

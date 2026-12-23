// Package abroadsync keeps the first places of some categories as the AI
// services answer in Japanese, next to the Korean ones the weekly collection
// stores. It downloads slowly under the key's limit, refreshes about weekly, and
// a visitor never waits on it: the page shows whatever has been stored.
package abroadsync

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"sync/atomic"
	"time"

	"picker/domain/ranking"
)

// Source downloads a category's first places in a language; *genrank.Client implements it.
type Source interface {
	RankingsIn(ctx context.Context, slug, language string, limit int) (ranking.Category, []byte, error)
}

// Stored is what is kept for one category.
type Stored struct {
	Payload   []byte
	FetchedAt time.Time
}

// Store keeps the answers between runs.
type Store interface {
	SaveAbroad(ctx context.Context, language, slug string, payload []byte) error
	AllAbroad(ctx context.Context, language string) (map[string]Stored, error)
}

// Entry is one category's answer in the other language.
type Entry struct {
	Category  ranking.Category
	FetchedAt time.Time
}

// Places is how many places are kept for each category.
const Places = 5

type Syncer struct {
	Source   Source
	Store    Store
	Language string
	Slugs    func() []string
	Log      *slog.Logger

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

// All returns what is loaded, by category key; nil before the first load.
func (s *Syncer) All() map[string]Entry {
	if m := s.data.Load(); m != nil {
		return *m
	}
	return nil
}

// Load reads what is stored, without calling the source.
func (s *Syncer) Load(ctx context.Context) error {
	stored, err := s.Store.AllAbroad(ctx, s.Language)
	if err != nil {
		return err
	}
	s.publish(stored)
	return nil
}

func (s *Syncer) publish(stored map[string]Stored) {
	out := map[string]Entry{}
	for slug, st := range stored {
		var c ranking.Category
		if err := json.Unmarshal(st.Payload, &c); err != nil {
			s.Log.Warn("stored answer not read", "language", s.Language, "category", slug, "err", err)
			continue
		}
		out[slug] = Entry{Category: c, FetchedAt: st.FetchedAt}
	}
	s.data.Store(&out)
}

// Sync downloads the categories that are missing or old and returns how many.
// It stops at once when the quota is gone and waits out a per-minute limit.
func (s *Syncer) Sync(ctx context.Context) (int, error) {
	stored, err := s.Store.AllAbroad(ctx, s.Language)
	if err != nil {
		return 0, err
	}
	type job struct {
		slug string
		at   time.Time
	}
	var todo []job
	for _, slug := range s.Slugs() {
		st, ok := stored[slug]
		if !ok || s.now().Sub(st.FetchedAt) > s.MaxAge {
			todo = append(todo, job{slug, st.FetchedAt})
		}
	}
	sort.SliceStable(todo, func(i, j int) bool { return todo[i].at.Before(todo[j].at) })

	fetched := 0
	for _, j := range todo {
		if !pause(ctx, s.Gap) {
			break
		}
		_, body, err := s.Source.RankingsIn(ctx, j.slug, s.Language, Places)
		var limit *ranking.LimitError
		if errors.As(err, &limit) {
			if limit.Quota {
				s.Log.Warn("source quota used up, download stopped", "language", s.Language, "fetched", fetched)
				break
			}
			wait := limit.RetryAfter
			if wait <= 0 || wait > 2*time.Minute {
				wait = 30 * time.Second
			}
			if !pause(ctx, wait) {
				break
			}
			_, body, err = s.Source.RankingsIn(ctx, j.slug, s.Language, Places)
		}
		if err != nil {
			s.Log.Warn("answer not downloaded", "language", s.Language, "category", j.slug, "err", err)
			continue
		}
		if err := s.Store.SaveAbroad(ctx, s.Language, j.slug, body); err != nil {
			s.Log.Warn("answer not saved", "language", s.Language, "category", j.slug, "err", err)
			continue
		}
		stored[j.slug] = Stored{Payload: body, FetchedAt: s.now()}
		fetched++
		if fetched%5 == 0 {
			s.publish(stored)
		}
	}
	s.publish(stored)
	return fetched, ctx.Err()
}

// Run loads what is stored at once, then syncs after startDelay and every `every`.
func (s *Syncer) Run(ctx context.Context, startDelay, every time.Duration) {
	if err := s.Load(ctx); err != nil {
		s.Log.Warn("stored answers not loaded", "language", s.Language, "err", err)
	}
	if !pause(ctx, startDelay) {
		return
	}
	for {
		if n, err := s.Sync(ctx); err != nil && ctx.Err() == nil {
			s.Log.Warn("download run failed", "language", s.Language, "err", err)
		} else if n > 0 {
			s.Log.Info("answers downloaded", "language", s.Language, "count", n)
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

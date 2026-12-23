// Command server serves the receipt and brand-card UI and keeps the ranking
// snapshot fresh.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"picker/api"
	"picker/application/abroadsync"
	"picker/application/collector"
	"picker/application/lookup"
	"picker/application/placesync"
	"picker/application/questionsync"
	"picker/application/snapshot"
	"picker/domain/abroad"
	"picker/domain/place"
	"picker/domain/situation"
	"picker/infrastructure/catalog"
	"picker/infrastructure/genrank"
	"picker/infrastructure/store"
	"picker/web"
)

type config struct {
	Addr          string
	DatabaseURL   string
	APIKey        string
	APIBase       string
	DataDir       string
	CallInterval  time.Duration
	CheckInterval time.Duration
	// LookupBudget is how many calls per day visitors' searches may spend on
	// the ranking source; the weekly collection has its own, separate need.
	LookupBudget int
	// SearchPerMinute limits each visitor's searches and category pages.
	SearchPerMinute int
	// QuestionGap is the pause between two downloads of a category's questions;
	// QuestionStartDelay lets the weekly collection go first after a start.
	QuestionGap        time.Duration
	QuestionStartDelay time.Duration
}

func loadConfig() config {
	return config{
		Addr:            ":" + env("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		APIKey:          os.Getenv("GENRANK_API_KEY"),
		APIBase:         env("GENRANK_BASE_URL", "https://www.genrank.com"),
		DataDir:         env("DATA_DIR", "data"),
		CallInterval:    duration("COLLECT_CALL_INTERVAL", 7*time.Second), // under 10 calls/min, the limit of a key issued on the site
		CheckInterval:   duration("COLLECT_CHECK_INTERVAL", time.Hour),
		LookupBudget:    number("LOOKUP_DAILY_BUDGET", 150),
		SearchPerMinute: number("SEARCH_PER_MINUTE", 30),

		QuestionGap:        duration("QUESTIONS_CALL_INTERVAL", 4*time.Second), // about 15 a minute, under the key's 30
		QuestionStartDelay: duration("QUESTIONS_START_DELAY", 5*time.Minute),
	}
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := loadConfig()
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	aliases, err := catalog.LoadAliases(cfg.DataDir + "/aliases.yml")
	if err != nil {
		return err
	}
	situations, err := catalog.LoadSituations(cfg.DataDir + "/situations.yml")
	if err != nil {
		return err
	}
	extraSlugs, err := catalog.LoadSlugs(cfg.DataDir + "/categories.txt")
	if err != nil {
		return err
	}
	terms, err := catalog.LoadTerms(cfg.DataDir + "/terms.yml")
	if err != nil {
		return err
	}

	originTable, err := catalog.LoadOrigins(cfg.DataDir + "/origins.yml")
	if err != nil {
		return err
	}
	origins := abroad.NewOrigins(originTable)
	regions, err := catalog.LoadRegions(cfg.DataDir + "/regions.yml")
	if err != nil {
		return err
	}

	holder := &snapshot.Holder{}
	refresher := &snapshot.Refresher{
		Source: st, Aliases: aliases, Terms: terms, Holder: holder,
		Now: time.Now, Every: cfg.CheckInterval, Log: log,
	}
	if err := refresher.Reload(ctx); err != nil {
		return err
	}
	search := &lookup.Service{
		Store: st, States: holder, Reloader: refresher, Log: log,
		Budget:  lookup.NewBudget(0, time.Now), // no key, nothing to spend
		WarmGap: 3 * time.Second, WarmRetry: 30 * time.Second,
		Situations: situations,
	}
	// The questions asked about each category let a search find a situation ("원룸", "신생아").
	// What is stored is used at once; downloading the rest needs the key.
	questions := &questionsync.Syncer{
		States: holder, Store: st, Log: log,
		Gap: cfg.QuestionGap, MaxAge: 30 * 24 * time.Hour, MaxPerRun: 250,
	}
	search.Questions = questions
	// What the AI services answer in Japanese for the same categories, for the comparison page.
	japan := &abroadsync.Syncer{
		Store: st, Language: "ja", Log: log, Gap: cfg.QuestionGap, MaxAge: 7 * 24 * time.Hour,
		Slugs: func() []string { return collector.SituationSlugs(situations, nil) },
	}
	// The places the AI services name in each region, for the pages that follow the weather.
	places := &placesync.Syncer{
		Store: st, Log: log, Gap: cfg.QuestionGap, MaxAge: 7 * 24 * time.Hour, Leaves: place.Keys(),
		Regions: func() []string {
			out := make([]string, 0, len(regions))
			for _, r := range regions {
				out = append(out, r.Slug)
			}
			return out
		},
	}
	if cfg.APIKey == "" {
		if err := places.Load(ctx); err != nil {
			log.Warn("stored places not loaded", "err", err)
		}
		if err := questions.Load(ctx); err != nil {
			log.Warn("stored questions not loaded", "err", err)
		}
		if err := japan.Load(ctx); err != nil {
			log.Warn("stored Japanese answers not loaded", "err", err)
		}
		log.Warn("GENRANK_API_KEY not set: serving stored data only")
	} else {
		client := genrank.NewClient(cfg.APIBase, cfg.APIKey)
		search.Source = client
		search.Budget = lookup.NewBudget(cfg.LookupBudget, time.Now)
		refresher.Runner = &collector.Collector{
			Source: client, Store: st,
			Interval: cfg.CallInterval, Backoff: time.Minute, Log: log,
		}
		slugs := collector.SituationSlugs(situations, extraSlugs)
		log.Info("categories to collect", "count", len(slugs))
		refresher.Slugs = func(context.Context) []string { return slugs }
		go refresher.Run(ctx)
		go warmSituations(ctx, search, situations, cfg.CheckInterval)
		questions.Source = client
		go questions.Run(ctx, cfg.QuestionStartDelay, 6*time.Hour)
		japan.Source = client
		go japan.Run(ctx, cfg.QuestionStartDelay/2, 6*time.Hour)
		places.Source = client
		go places.Run(ctx, cfg.QuestionStartDelay, 6*time.Hour)
	}

	webFS, err := fs.Sub(web.Out, "out")
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: (&api.Handler{
			State: holder, Situations: situations, Lookup: search, Abroad: japan, Origins: origins, Places: places, Regions: regions,
			Limit: api.NewLimiter(cfg.SearchPerMinute, time.Now), Web: webFS,
		}).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", cfg.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func duration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil && d > 0 {
		return d
	}
	return def
}

// number reads an integer from the environment, or the default when it is unset or not a number.
func number(name string, def int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return def
	}
	return n
}

// warmSituations keeps the matrices of the situations' categories stored for
// the week being served, so the situation screens can show how far the AI
// services agree without a visitor having to wait for it. A stored matrix costs
// nothing to check, so doing it every interval only calls the source after a
// new week has been loaded.
func warmSituations(ctx context.Context, search *lookup.Service, situations []situation.Situation, every time.Duration) {
	var keys []string
	seen := map[string]bool{}
	for _, s := range situations {
		for _, it := range s.Items {
			if !seen[it.Category] {
				seen[it.Category] = true
				keys = append(keys, it.Category)
			}
		}
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		search.Warm(keys)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

package collector

import (
	"context"
	"log/slog"

	"picklist/domain/ranking"
)

// CategoryLister returns the categories the API knows; *genrank.Client implements it.
type CategoryLister interface {
	Categories(ctx context.Context) ([]ranking.CategoryRef, error)
}

// ResolveSlugs asks the API for the category list and falls back to the given
// slugs (data/categories.txt) when the list is unavailable.
func ResolveSlugs(ctx context.Context, l CategoryLister, fallback []string, log *slog.Logger) []string {
	cats, err := l.Categories(ctx)
	if err != nil {
		log.Warn("category list unavailable, using data/categories.txt", "err", err, "fallback", len(fallback))
		return fallback
	}
	slugs := make([]string, len(cats))
	for i, c := range cats {
		slugs[i] = c.Slug
	}
	log.Info("category list loaded", "categories", len(slugs))
	return slugs
}

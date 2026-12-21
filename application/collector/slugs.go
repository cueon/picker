package collector

import (
	"picklist/domain/situation"
)

// SituationSlugs lists the categories to collect: the ones the situations use,
// then any extra slugs (data/categories.txt), each once. A key issued on the
// site allows 100 calls a day and 1,000 a month, so collecting the whole
// category tree is not possible; only what the screens show is fetched.
func SituationSlugs(situations []situation.Situation, extra []string) []string {
	seen := map[string]bool{}
	var slugs []string
	add := func(slug string) {
		if slug != "" && !seen[slug] {
			seen[slug] = true
			slugs = append(slugs, slug)
		}
	}
	for _, s := range situations {
		for _, item := range s.Items {
			add(item.Category)
		}
	}
	for _, slug := range extra {
		add(slug)
	}
	return slugs
}

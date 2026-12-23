// Package catalog loads the hand-maintained files in data/: brand aliases and
// the situations ("자취 시작" and so on) shown on the home screen.
package catalog

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"picker/domain/match"
	"picker/domain/situation"
)

func LoadAliases(path string) (match.Aliases, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var groups map[string][]string
	if err := yaml.Unmarshal(raw, &groups); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return match.NewAliases(groups), nil
}

func LoadSituations(path string) ([]situation.Situation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []situation.Situation
	if err := yaml.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, s := range list {
		if s.ID == "" || s.Name == "" {
			return nil, fmt.Errorf("%s: every situation needs an id and a name", path)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("%s: duplicate situation id %q", path, s.ID)
		}
		seen[s.ID] = true
		for _, it := range s.Items {
			if it.Label == "" || it.Category == "" {
				return nil, fmt.Errorf("%s: situation %q has an item without label or category", path, s.ID)
			}
			if it.Lead < 0 || it.Lead > situation.MaxLead {
				return nil, fmt.Errorf("%s: situation %q item %q has a lead outside 0..%d days", path, s.ID, it.Label, situation.MaxLead)
			}
			if it.Lead > 0 && s.Anchor == "" {
				return nil, fmt.Errorf("%s: situation %q has leads but no anchor", path, s.ID)
			}
		}
	}
	return list, nil
}

// LoadTerms reads data/terms.yml: words people search for, each with the keys
// of the categories to show for it.
func LoadTerms(path string) (map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var terms map[string][]string
	if err := yaml.Unmarshal(raw, &terms); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for word, keys := range terms {
		if len(keys) == 0 {
			return nil, fmt.Errorf("%s: the term %q has no category", path, word)
		}
	}
	return terms, nil
}

// LoadOrigins reads data/origins.yml: brand words by country code (KR, JP, ETC).
func LoadOrigins(path string) (map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var table map[string][]string
	if err := yaml.Unmarshal(raw, &table); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for code := range table {
		switch code {
		case "KR", "JP", "ETC":
		default:
			return nil, fmt.Errorf("%s: unknown country code %q (use KR, JP or ETC)", path, code)
		}
	}
	return table, nil
}

// LoadSlugs reads one category slug per line; blank lines and # comments are ignored.
func LoadSlugs(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			slugs = append(slugs, line)
		}
	}
	return slugs, nil
}

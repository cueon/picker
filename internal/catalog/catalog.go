// Package catalog loads the hand-maintained files in data/: brand aliases and
// the situations ("자취 시작" and so on) shown on the home screen.
package catalog

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"picklist/internal/match"
)

// Situation is a life event with a checklist of things to buy.
type Situation struct {
	ID    string          `yaml:"id" json:"id"`
	Name  string          `yaml:"name" json:"name"`
	Desc  string          `yaml:"desc" json:"desc"`
	Items []SituationItem `yaml:"items" json:"-"`
}

// SituationItem is one thing to buy, backed by one GenRank category.
// Service items (streaming, apps) are not sold in shops, so they get no shop link.
type SituationItem struct {
	Label    string `yaml:"label"`
	Category string `yaml:"category"` // GenRank category slug
	Service  bool   `yaml:"service"`
}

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

func LoadSituations(path string) ([]Situation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []Situation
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
		}
	}
	return list, nil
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

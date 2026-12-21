package ranking

import "testing"

func rankOf(n int) *int { return &n }

func TestTrendOf(t *testing.T) {
	c := Category{Entries: []Entry{
		{Name: "a", Rank: 1, PreviousRank: rankOf(3)},
		{Name: "b", Rank: 2, PreviousRank: rankOf(1)},
		{Name: "c", Rank: 3, PreviousRank: rankOf(3)},
		{Name: "d", Rank: 4},
	}}
	want := []Trend{TrendUp, TrendDown, TrendSame, TrendNew}
	for i, e := range c.Entries {
		if got := c.TrendOf(e); got != want[i] {
			t.Errorf("%s: trend = %q, want %q", e.Name, got, want[i])
		}
	}
}

func TestTrendOfNeedsSomethingToCompareWith(t *testing.T) {
	// No entry has a previous rank: a brand-new category, so nothing is "new".
	c := Category{Entries: []Entry{{Name: "a", Rank: 1}, {Name: "b", Rank: 2}}}
	for _, e := range c.Entries {
		if got := c.TrendOf(e); got != "" {
			t.Errorf("%s: trend = %q, want none", e.Name, got)
		}
	}
}

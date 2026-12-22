package situation

import (
	"testing"

	"picker/domain/index"
	"picker/domain/ranking"
)

func TestChangesListsAMovedFirstPlaceBeforeSmallerMoves(t *testing.T) {
	items := []Item{
		{Label: "노트북", Picks: []index.Pick{
			{Rank: 1, Name: "LG 그램", Trend: ranking.TrendSame},
			{Rank: 3, Name: "ThinkPad", Trend: ranking.TrendUp, PrevRank: 4},
		}},
		{Label: "필기구", Picks: []index.Pick{
			{Rank: 1, Name: "라미", Trend: ranking.TrendUp, PrevRank: 2},
			{Rank: 2, Name: "제트스트림", Trend: ranking.TrendDown, PrevRank: 1},
			{Rank: 3, Name: "카쿠노", Trend: ranking.TrendNew},
		}},
	}
	got := changes(items)
	if len(got) != 4 || got[0].Name != "라미" {
		t.Fatalf("a new first place comes first: %+v", got)
	}
	for _, c := range got {
		if c.Name == "LG 그램" {
			t.Fatalf("an unchanged pick is not a change: %+v", got)
		}
	}
}

func TestChangesAreCappedAndNeverNil(t *testing.T) {
	if got := changes(nil); got == nil || len(got) != 0 {
		t.Fatalf("no changes is an empty list, got %#v", got)
	}
	var picks []index.Pick
	for i := 1; i <= 8; i++ {
		picks = append(picks, index.Pick{Rank: i, Name: "b", Trend: ranking.TrendUp, PrevRank: i + 1})
	}
	if got := changes([]Item{{Label: "x", Picks: picks}}); len(got) != MaxChanges {
		t.Fatalf("len = %d, want %d", len(got), MaxChanges)
	}
}

func TestChangeTextSaysWhatMoved(t *testing.T) {
	cases := map[string]Change{
		"지난주 4위에서 3위로 올랐어요":         {Rank: 3, PrevRank: 4, Trend: ranking.TrendUp},
		"지난주 1위에서 2위로 내려갔어요":        {Rank: 2, PrevRank: 1, Trend: ranking.TrendDown},
		"지난주 2위에서 1위로 올라 1위가 바뀌었어요": {Rank: 1, PrevRank: 2, Trend: ranking.TrendUp},
		"이번 주 새로 순위에 올랐어요":          {Rank: 3, Trend: ranking.TrendNew},
	}
	for want, c := range cases {
		if got := ChangeText(c); got != want {
			t.Errorf("ChangeText(%+v) = %q, want %q", c, got, want)
		}
	}
}

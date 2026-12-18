package situation

import (
	"testing"

	"picklist/internal/catalog"
	"picklist/internal/index"
)

type fakeRanker map[string]index.CategoryTop

func (f fakeRanker) Top(slug string, n int) (index.CategoryTop, bool) {
	top, ok := f[slug]
	if ok && len(top.Picks) > n {
		top.Picks = top.Picks[:n]
	}
	return top, ok
}

func TestBuildKeepsEveryItemAndMarksMissingOnes(t *testing.T) {
	r := fakeRanker{
		"fridge": {Name: "냉장고", Picks: []index.Pick{
			{Rank: 1, BrandID: "a", Name: "삼성전자"}, {Rank: 2, BrandID: "b", Name: "LG"},
			{Rank: 3, BrandID: "c", Name: "위니아"}, {Rank: 4, BrandID: "d", Name: "캐리어"},
		}},
	}
	s := catalog.Situation{ID: "s", Name: "자취", Items: []catalog.SituationItem{
		{Label: "냉장고", Category: "fridge"},
		{Label: "전자레인지", Category: "missing"},
		{Label: "영상 스트리밍", Category: "ott", Service: true},
	}}

	got := Build(s, r)

	if len(got.Items) != 3 {
		t.Fatalf("items = %d, want 3 (missing ones must stay)", len(got.Items))
	}
	if got.Found != 1 || !got.Items[0].Found || got.Items[1].Found {
		t.Fatalf("found flags wrong: %+v", got)
	}
	if n := len(got.Items[0].Picks); n != PicksPerItem {
		t.Fatalf("picks = %d, want %d", n, PicksPerItem)
	}
	if got.Items[1].Picks == nil {
		t.Fatal("picks must be an empty list, not null, for the JSON consumer")
	}
	if !got.Items[2].Service {
		t.Fatal("service flag must be carried through")
	}
}

package situation

import (
	"testing"

	"picklist/domain/index"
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
	s := Situation{ID: "s", Name: "자취", Items: []SituationItem{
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

func TestFavoritesAreBrandsInSeveralItems(t *testing.T) {
	r := fakeRanker{
		"fridge": {Name: "냉장고", Picks: []index.Pick{
			{Rank: 1, BrandID: "samsung", Name: "삼성전자"}, {Rank: 2, BrandID: "lg", Name: "LG전자"}, {Rank: 3, BrandID: "winia", Name: "위니아"},
		}},
		"washer": {Name: "세탁기", Picks: []index.Pick{
			{Rank: 1, BrandID: "lg", Name: "LG전자"}, {Rank: 2, BrandID: "samsung", Name: "삼성전자"}, {Rank: 3, BrandID: "bosch", Name: "보쉬"},
		}},
		"tv": {Name: "TV", Picks: []index.Pick{
			{Rank: 1, BrandID: "samsung", Name: "삼성전자"}, {Rank: 2, BrandID: "lg", Name: "LG전자"}, {Rank: 3, BrandID: "tcl", Name: "TCL"},
		}},
	}
	s := Situation{ID: "s", Name: "자취", Items: []SituationItem{
		{Label: "냉장고", Category: "fridge"}, {Label: "세탁기", Category: "washer"}, {Label: "TV", Category: "tv"},
	}}

	got := Build(s, r).Favorites

	if len(got) != 2 {
		t.Fatalf("favorites = %+v, want 2 (winia, bosch, tcl appear once and must not count)", got)
	}
	// Both appear in all 3 items; Samsung's ranks (1+2+1) beat LG's (2+1+2).
	if got[0].Name != "삼성전자" || got[0].Count != 3 || got[1].Name != "LG전자" || got[1].Count != 3 {
		t.Fatalf("favorites = %+v", got)
	}
}

func TestNoFavoritesWhenNothingRepeats(t *testing.T) {
	r := fakeRanker{
		"a": {Name: "A", Picks: []index.Pick{{Rank: 1, BrandID: "x", Name: "X"}}},
		"b": {Name: "B", Picks: []index.Pick{{Rank: 1, BrandID: "y", Name: "Y"}}},
	}
	s := Situation{ID: "s", Items: []SituationItem{{Label: "A", Category: "a"}, {Label: "B", Category: "b"}}}
	got := Build(s, r).Favorites
	if got == nil || len(got) != 0 {
		t.Fatalf("favorites = %#v, want an empty list (not null) for the JSON consumer", got)
	}
}

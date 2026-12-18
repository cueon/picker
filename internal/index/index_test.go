package index

import (
	"testing"

	"picklist/internal/match"
)

func sample() []Entry {
	return []Entry{
		{"ott", "영상 스트리밍 앱", 1, "넷플릭스"},
		{"ott", "영상 스트리밍 앱", 2, "TVING"},
		{"ott", "영상 스트리밍 앱", 3, "쿠팡플레이"},
		{"movie", "영화 앱", 1, "넷플릭스"},
		{"movie", "영화 앱", 2, "TVING"},
		{"sports", "스포츠 중계", 1, "쿠팡플레이"},
		{"sports", "스포츠 중계", 2, "TVING"},
	}
}

func TestBuildGroupsByBrand(t *testing.T) {
	idx := Build(sample(), nil)
	if idx.Len() != 3 || idx.Categories() != 3 {
		t.Fatalf("brands=%d categories=%d, want 3 and 3", idx.Len(), idx.Categories())
	}
}

func TestCardSummary(t *testing.T) {
	idx := Build(sample(), nil)
	card, ok := idx.Card(match.Key("TVING"))
	if !ok {
		t.Fatal("TVING not found")
	}
	if card.Summary.Categories != 3 || card.Summary.FirstPlace != 0 {
		t.Fatalf("summary = %+v", card.Summary)
	}
	if got, want := card.Summary.AvgRank, 2.0; got != want {
		t.Fatalf("avg rank = %v, want %v", got, want)
	}
	if card.Appearances[0].Rank != 2 {
		t.Fatalf("appearances must be best-first: %+v", card.Appearances)
	}
}

func TestCoBrandsRankedBySharedCategories(t *testing.T) {
	idx := Build(sample(), nil)
	card, _ := idx.Card(match.Key("넷플릭스"))
	if len(card.CoBrands) != 2 {
		t.Fatalf("co-brands = %+v", card.CoBrands)
	}
	// TVING shares 2 categories with Netflix, 쿠팡플레이 shares 1.
	if card.CoBrands[0].Name != "TVING" || card.CoBrands[0].Shared != 2 {
		t.Fatalf("first co-brand = %+v", card.CoBrands[0])
	}
}

func TestAliasMergesRowsAndKeepsBestRank(t *testing.T) {
	aliases := match.NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	idx := Build([]Entry{
		{"tv", "TV", 3, "삼성"},
		{"tv", "TV", 1, "Samsung"}, // same brand twice in one category
		{"phone", "스마트폰", 2, "삼성전자"},
	}, aliases)

	if idx.Len() != 1 {
		t.Fatalf("aliases must merge into one brand, got %d", idx.Len())
	}
	card, _ := idx.Card(match.Key("삼성전자"))
	if card.Summary.Categories != 2 || card.Appearances[0].Rank != 1 {
		t.Fatalf("card = %+v", card)
	}
}

func TestBuildIgnoresInvalidRows(t *testing.T) {
	idx := Build([]Entry{{"a", "A", 0, "무효"}, {"a", "A", 1, "  "}}, nil)
	if idx.Len() != 0 {
		t.Fatalf("invalid rows must be skipped, got %d brands", idx.Len())
	}
}

func TestUnknownBrand(t *testing.T) {
	if _, ok := Build(sample(), nil).Card("없음"); ok {
		t.Fatal("unknown brand must not produce a card")
	}
}

func TestTopReturnsBestRankedFirstAndHonoursLimit(t *testing.T) {
	idx := Build(sample(), nil)
	top, ok := idx.Top("ott", 2)
	if !ok || top.Name != "영상 스트리밍 앱" || len(top.Picks) != 2 {
		t.Fatalf("top = %+v ok=%v", top, ok)
	}
	if top.Picks[0].Name != "넷플릭스" || top.Picks[0].Rank != 1 || top.Picks[1].Name != "TVING" {
		t.Fatalf("picks = %+v", top.Picks)
	}
	if _, ok := idx.Top("nope", 3); ok {
		t.Fatal("unknown category must report ok=false")
	}
}

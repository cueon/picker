package directory

import (
	"testing"

	"picklist/domain/ranking"
)

func sample() []ranking.CategoryRef {
	return []ranking.CategoryRef{
		{Key: "products", Name: "제품", Level: 1, Brands: 9000},
		{Key: "products-home", Name: "홈", Level: 2, Parent: "products", Brands: 1000},
		{Key: "products-home-vacuums", Name: "청소기 및 로봇청소기", Level: 3, Parent: "products-home", Brands: 427},
		{Key: "products-home-appliances-major", Name: "대형 가전", Level: 3, Parent: "products-home", Brands: 459},
		{Key: "products-electronics-computers", Name: "컴퓨터 및 노트북", Level: 3, Parent: "products", Brands: 478},
		{Key: "services-home-cleaning", Name: "청소업체", Level: 3, Parent: "services", Brands: 200},
		{Key: "services-retail-electronics", Name: "가전 양판점", Level: 3, Parent: "services", Brands: 0},
	}
}

func keys(hits []Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Category.Key
	}
	return out
}

func TestSearchByPartOfTheName(t *testing.T) {
	d := New(sample(), nil)
	got := d.Search("노트북", 5)
	if len(got) != 1 || got[0].Category.Key != "products-electronics-computers" || got[0].Via != ViaName {
		t.Fatalf("hits = %+v", got)
	}
}

func TestExactBeatsPrefixBeatsSubstring(t *testing.T) {
	d := New(sample(), nil)
	// "청소" is a prefix of both; the shorter exact-ish match is not exact, so more brands wins.
	got := keys(d.Search("청소", 5))
	if len(got) != 2 || got[0] != "products-home-vacuums" {
		t.Fatalf("hits = %v, want the category with more brands first", got)
	}
	if got := keys(d.Search("대형 가전", 5)); len(got) != 1 || got[0] != "products-home-appliances-major" {
		t.Fatalf("exact name = %v", got)
	}
}

func TestTermPointsAtACategoryTheNameDoesNotMention(t *testing.T) {
	d := New(sample(), map[string][]string{"냉장고": {"products-home-appliances-major"}, "세탁기": {"products-home-appliances-major"}})
	got := d.Search("냉장고", 5)
	if len(got) != 1 || got[0].Category.Key != "products-home-appliances-major" || got[0].Via != ViaTerm {
		t.Fatalf("hits = %+v", got)
	}
	// A prefix of a term works while typing.
	if got := d.Search("냉장", 5); len(got) != 1 || got[0].Via != ViaTerm {
		t.Fatalf("prefix hits = %+v", got)
	}
}

func TestTermsPointingAtMissingOrEmptyCategoriesAreDropped(t *testing.T) {
	d := New(sample(), map[string][]string{
		"양판점": {"services-retail-electronics"}, // no brands
		"유령":  {"does-not-exist"},
	})
	if len(d.Search("양판점", 5)) != 0 || len(d.Search("유령", 5)) != 0 {
		t.Fatal("a term must never lead to a category without a ranking")
	}
	if len(d.Skipped()) != 2 {
		t.Fatalf("skipped = %v", d.Skipped())
	}
}

func TestCategoriesWithoutBrandsAreNotSearchable(t *testing.T) {
	d := New(sample(), nil)
	if got := d.Search("양판점", 5); len(got) != 0 {
		t.Fatalf("hits = %+v", got)
	}
	if d.Len() != 6 {
		t.Fatalf("Len = %d, want 6", d.Len())
	}
}

func TestShortOrBlankQueriesFindNothing(t *testing.T) {
	d := New(sample(), nil)
	for _, q := range []string{"", " ", "청", "  가 "} {
		if got := d.Search(q, 5); len(got) != 0 {
			t.Errorf("%q found %v", q, keys(got))
		}
	}
}

func TestSpacingAndCaseAreIgnored(t *testing.T) {
	d := New(sample(), nil)
	if got := d.Search("컴퓨터및노트북", 5); len(got) != 1 {
		t.Fatalf("hits = %v", keys(got))
	}
}

func TestLimitIsHonoured(t *testing.T) {
	if got := New(sample(), nil).Search("청소", 1); len(got) != 1 {
		t.Fatalf("hits = %v", keys(got))
	}
}

func TestASubstringDoesNotCrossWordBreaks(t *testing.T) {
	d := New([]ranking.CategoryRef{
		{Key: "cat-food", Name: "고양이 사료 및 간식", Level: 3, Brands: 100},
		{Key: "moving", Name: "이사 및 물류 서비스", Level: 2, Brands: 100},
		{Key: "laptops", Name: "컴퓨터 및 노트북", Level: 3, Brands: 100},
	}, nil)

	got := keys(d.Search("이사", 5))
	if len(got) != 1 || got[0] != "moving" {
		t.Fatalf("hits = %v, \"고양이 사료\" must not match 이사", got)
	}
	if got := keys(d.Search("노트북", 5)); len(got) != 1 || got[0] != "laptops" {
		t.Fatalf("a word at the end of a name still matches: %v", got)
	}
	if got := keys(d.Search("컴퓨터 및 노트북", 5)); len(got) != 1 {
		t.Fatalf("the full name with spaces matches: %v", got)
	}
}

func TestAnUnfinishedTermDoesNotOutrankANameThatStartsWithTheQuery(t *testing.T) {
	d := New([]ranking.CategoryRef{
		{Key: "vacuums", Name: "청소기 및 로봇청소기", Level: 3, Brands: 400},
		{Key: "cleaning", Name: "청소업체", Level: 3, Brands: 200},
	}, map[string][]string{"청소업체": {"cleaning"}})
	got := keys(d.Search("청소", 5))
	if len(got) != 2 || got[0] != "vacuums" {
		t.Fatalf("hits = %v, the product category must come first", got)
	}
}

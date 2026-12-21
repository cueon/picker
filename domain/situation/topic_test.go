package situation

import (
	"reflect"
	"testing"

	"picker/domain/ranking"
)

func TestTopicWordsKeepsTheNounOfAQuestion(t *testing.T) {
	for query, want := range map[string][]string{
		"고양이":            {"고양이"},
		"고양이 키우는데 필요한 것": {"고양이"},
		"이사하는데 필요한 것":    {"이사"},
		"신생아 용품":         {"신생아"},
		"신혼집 꾸미기":        {"신혼집"},
		"고양이를 키워요":       {"고양이"},
		"  ":             nil,
		"것":              nil,
		"a":              nil,
	} {
		if got := TopicWords(query); !reflect.DeepEqual(got, want) {
			t.Errorf("TopicWords(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestTopicWordsReturnsAtMostThree(t *testing.T) {
	if got := TopicWords("고양이 강아지 햄스터 토끼"); len(got) != 3 {
		t.Fatalf("got %v, want 3 words", got)
	}
}

func cat(key, name string, brands int, parent string) ranking.CategoryRef {
	return ranking.CategoryRef{Key: key, Name: name, Brands: brands, Parent: parent}
}

func TestTopicItemsKeepsOnlyRankedProductsAndTheNarrowerOnes(t *testing.T) {
	cats := []ranking.CategoryRef{
		cat("services-pets", "반려동물 서비스", 300, ""), // not a product
		cat("products-pets", "반려동물 용품", 500, ""),  // the parent of the next ones
		cat("products-pets-food", "고양이 사료 및 간식", 400, "products-pets"),
		cat("products-pets-food", "고양이 사료 및 간식", 400, "products-pets"), // twice
		cat("products-pets-toys", "반려동물 장난감", 300, "products-pets"),
		cat("products-pets-tech", "펫테크 기기", 200, "products-pets"),
		cat("products-pets-empty", "순위 없음", 0, "products-pets"), // no ranking
	}
	items := TopicItems(cats)
	var keys []string
	for _, it := range items {
		keys = append(keys, it.Category)
	}
	want := []string{"products-pets-food", "products-pets-toys", "products-pets-tech"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if items[0].Label != "고양이 사료 및 간식" {
		t.Fatalf("label = %q", items[0].Label)
	}
}

func TestTopicItemsNeedsEnoughOfThem(t *testing.T) {
	two := []ranking.CategoryRef{cat("products-a", "가", 10, ""), cat("products-b", "나", 10, "")}
	if got := TopicItems(two); got != nil {
		t.Fatalf("two categories are not a checklist, got %v", got)
	}
	// People, places and shows that a loose word also finds are not things to buy.
	noise := []ranking.CategoryRef{cat("people-x", "운동선수", 10, ""), cat("places-y", "국가", 10, ""), cat("media-z", "TV", 10, ""), cat("products-a", "가", 10, "")}
	if got := TopicItems(noise); got != nil {
		t.Fatalf("noise must not make a topic, got %v", got)
	}
}

func TestTopicItemsCapsTheList(t *testing.T) {
	var cats []ranking.CategoryRef
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		cats = append(cats, cat("products-"+k, k+k, 10, ""))
	}
	if got := TopicItems(cats); len(got) != MaxTopicItems {
		t.Fatalf("got %d items, want %d", len(got), MaxTopicItems)
	}
}

func TestNewTopicIsMarkedAsMadeOnTheSpot(t *testing.T) {
	s := NewTopic("고양이", BasisQuestions, []SituationItem{{Label: "사료", Category: "products-x"}})
	if !s.Topic || s.ID != TopicID || s.Name != "고양이" || len(s.Items) != 1 {
		t.Fatalf("topic = %+v", s)
	}
	res := Build(s, fakeRanker{})
	if !res.Topic || res.Basis != BasisQuestions {
		t.Fatalf("the result must say it is a topic and how it was found: %+v", res)
	}
	// The screen reads their length, so they must be empty lists in the JSON, never null.
	if res.Unanimous == nil || res.Split == nil {
		t.Fatalf("unanimous=%v split=%v, want empty lists", res.Unanimous, res.Split)
	}
}

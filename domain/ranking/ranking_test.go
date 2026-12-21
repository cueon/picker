package ranking

import (
	"encoding/json"
	"testing"
)

func TestCategoryReadsV2ObjectAndLegacyString(t *testing.T) {
	cases := map[string]string{
		"v2 name_ko":  `{"category":{"key":"ott","name_ko":"영상 스트리밍 앱"},"rankings":[{"rank":1,"name":"넷플릭스","previous_rank":3}]}`,
		"legacy text": `{"category":"영상 스트리밍 앱","rankings":[{"rank":1,"name":"넷플릭스","previous_rank":3}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			var got Category
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if got.Name != "영상 스트리밍 앱" || len(got.Entries) != 1 || got.Entries[0].PreviousRank == nil || *got.Entries[0].PreviousRank != 3 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestCategoryFallsBackToKeyAndKeepsWeeks(t *testing.T) {
	var got Category
	body := `{"category":{"key":"ott"},"week_start":"2026-12-20","previous_week":"2026-12-13","rankings":[{"rank":1,"name":"a","previous_rank":null}]}`
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "ott" || got.WeekStart != "2026-12-20" || got.PreviousWeek != "2026-12-13" || got.Entries[0].PreviousRank != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestCategoryRejectsOtherShapes(t *testing.T) {
	var got Category
	if err := json.Unmarshal([]byte(`{"category":42,"rankings":[]}`), &got); err == nil {
		t.Fatal("a number is not a category")
	}
}

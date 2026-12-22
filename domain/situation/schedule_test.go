package situation

import (
	"testing"
	"time"
)

func TestScheduleCountsBackFromTheAnchorDay(t *testing.T) {
	res := Result{Items: []Item{
		{Label: "소형 가전", Lead: 7},
		{Label: "대형 가전", Lead: 28},
		{Label: "조명", Lead: 7},
		{Label: "스트리밍", Lead: 0},
	}}
	// A time of day in another zone must not move the calendar day.
	anchor := time.Date(2027, 3, 2, 23, 30, 0, 0, time.FixedZone("KST", 9*3600))
	got := Schedule(res, anchor)

	want := []struct {
		label string
		date  string
	}{
		{"대형 가전", "2027-02-02"},
		{"소형 가전", "2027-02-23"},
		{"조명", "2027-02-23"},
		{"스트리밍", "2027-03-02"},
	}
	if len(got) != len(want) {
		t.Fatalf("steps = %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Item.Label != w.label || got[i].Date.Format("2006-01-02") != w.date {
			t.Errorf("step %d = %s %s, want %s %s", i, got[i].Item.Label, got[i].Date.Format("2006-01-02"), w.label, w.date)
		}
	}
}

func TestScheduleKeepsChecklistOrderForTheSameDay(t *testing.T) {
	res := Result{Items: []Item{{Label: "b", Lead: 3}, {Label: "a", Lead: 3}}}
	got := Schedule(res, time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC))
	if got[0].Item.Label != "b" || got[1].Item.Label != "a" {
		t.Errorf("order = %s %s", got[0].Item.Label, got[1].Item.Label)
	}
}

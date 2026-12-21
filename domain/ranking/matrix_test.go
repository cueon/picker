package ranking

import (
	"encoding/json"
	"testing"
)

const matrixJSON = `{
  "surfaces": [
    {"model_id": "openai/gpt-6-luna", "name": "GPT-6 Luna", "role": "scored", "weight": 25},
    {"model_id": "anthropic/claude-haiku-5.5", "name": "Claude Haiku 5.5", "role": "scored", "weight": 19},
    {"model_id": "serpapi/naver-ai-overview", "name": "Naver AI Briefing", "role": "scored", "weight": 23},
    {"model_id": "x/watched", "name": "Watched", "role": "observed", "weight": 0}
  ],
  "rows": [
    {"id": "a", "name": "LG전자", "cells": [
      {"model_id": "openai/gpt-6-luna", "trials": 32, "mentions": 4},
      {"model_id": "anthropic/claude-haiku-5.5", "trials": 32, "mentions": 4},
      {"model_id": "serpapi/naver-ai-overview", "trials": 32, "mentions": 5},
      {"model_id": "x/watched", "trials": 32, "mentions": 9}]},
    {"id": "b", "name": "Samsung Electronics", "cells": [
      {"model_id": "openai/gpt-6-luna", "trials": 32, "mentions": 3},
      {"model_id": "anthropic/claude-haiku-5.5", "trials": 32, "mentions": 0},
      {"model_id": "serpapi/naver-ai-overview", "trials": 32, "mentions": 3}]},
    {"id": "c", "name": "위니아", "cells": [{"model_id": "openai/gpt-6-luna", "trials": 32, "mentions": 1}]}
  ]}`

func parse(t *testing.T) Matrix {
	t.Helper()
	var m Matrix
	if err := json.Unmarshal([]byte(matrixJSON), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAIsAreTheScoredSurfacesInOrderWithShortLabels(t *testing.T) {
	ais := parse(t).AIs()
	want := []string{"ChatGPT", "Claude", "네이버 AI 브리핑"}
	if len(ais) != 3 {
		t.Fatalf("ais = %+v, the observed surface must not count", ais)
	}
	for i, a := range ais {
		if a.Label != want[i] {
			t.Errorf("label %d = %q, want %q", i, a.Label, want[i])
		}
	}
}

func TestAgreementCountsServicesThatNameTheBrand(t *testing.T) {
	m := parse(t)
	a, ok := m.For("LG전자")
	if !ok || a.Count != 3 || a.Total != 3 || len(a.Cells) != 3 || a.Cells[2].Mentions != 5 {
		t.Fatalf("agreement = %+v ok=%v", a, ok)
	}
	a, _ = m.For("Samsung Electronics")
	if a.Count != 2 || a.Cells[1].Mentions != 0 || a.Cells[1].Trials != 32 {
		t.Fatalf("one service never named it: %+v", a)
	}
}

func TestAMissingCellIsNoMentionNotAnError(t *testing.T) {
	a, ok := parse(t).For("위니아")
	if !ok || a.Count != 1 || a.Total != 3 || len(a.Cells) != 3 {
		t.Fatalf("agreement = %+v ok=%v", a, ok)
	}
}

func TestBrandNamesMatchLikeEverywhereElse(t *testing.T) {
	if _, ok := parse(t).For("  samsung   electronics "); !ok {
		t.Fatal("spacing and case must not matter")
	}
	if _, ok := parse(t).For("없는 브랜드"); ok {
		t.Fatal("a brand that is not in the matrix has no agreement")
	}
}

func TestUnknownSurfaceFallsBackToTheNameTheSourceGives(t *testing.T) {
	if got := (Surface{ModelID: "new/model", Name: "Brand New"}).Label(); got != "Brand New" {
		t.Fatalf("label = %q", got)
	}
	if got := (Surface{ModelID: "openai/gpt-7-sol"}).Label(); got != "ChatGPT" {
		t.Fatalf("a new model version keeps its label, got %q", got)
	}
}

func TestMatrixWithoutScoredSurfacesHasNoAgreement(t *testing.T) {
	m := Matrix{Surfaces: []Surface{{ModelID: "x", Role: "observed"}}, Rows: []MatrixRow{{Name: "a"}}}
	if _, ok := m.For("a"); ok {
		t.Fatal("nothing to agree on")
	}
}

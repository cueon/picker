package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"picklist/domain/match"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAliases(t *testing.T) {
	a, err := LoadAliases(write(t, "삼성전자: [삼성, Samsung]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Resolve("SAMSUNG"); got != match.Key("삼성전자") {
		t.Fatalf("Resolve = %q", got)
	}
}

func TestLoadSituations(t *testing.T) {
	list, err := LoadSituations(write(t, `
- id: a
  name: 자취 시작
  desc: 설명
  items:
    - {label: 냉장고, category: fridge}
    - {label: 영상 스트리밍, category: ott, service: true}
`))
	if err != nil || len(list) != 1 || len(list[0].Items) != 2 {
		t.Fatalf("situations = %+v err=%v", list, err)
	}
	if list[0].Items[0].Service || !list[0].Items[1].Service {
		t.Fatalf("service flags = %+v", list[0].Items)
	}
}

func TestLoadSituationsRejectsBadData(t *testing.T) {
	cases := map[string]string{
		"id 없음":       "- name: x\n",
		"id 중복":       "- {id: a, name: x}\n- {id: a, name: y}\n",
		"항목에 카테고리 없음": "- id: a\n  name: x\n  items:\n    - {label: 냉장고}\n",
	}
	for name, body := range cases {
		if _, err := LoadSituations(write(t, body)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLoadSlugsSkipsCommentsAndBlanks(t *testing.T) {
	got, err := LoadSlugs(write(t, "# 주석\n\n a \nb\n  # 또 주석\n"))
	if err != nil || len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slugs = %v err=%v", got, err)
	}
}

func TestInvalidYAMLAndMissingFile(t *testing.T) {
	if _, err := LoadAliases(write(t, "a: [")); err == nil {
		t.Fatal("broken YAML must be an error")
	}
	if _, err := LoadSituations(filepath.Join(t.TempDir(), "none.yml")); err == nil {
		t.Fatal("missing file must be an error")
	}
}

func TestShippedSituationsLoad(t *testing.T) {
	list, err := LoadSituations("../../data/situations.yml")
	if err != nil || len(list) == 0 {
		t.Fatalf("data/situations.yml must load: %v (%d situations)", err, len(list))
	}
	for _, s := range list {
		if len(s.Items) == 0 {
			t.Fatalf("situation %q has no items", s.ID)
		}
	}
}

func TestLoadTerms(t *testing.T) {
	got, err := LoadTerms(write(t, "# 주석\n냉장고: [major]\n침대: [furniture, mattresses]\n"))
	if err != nil || len(got) != 2 || got["냉장고"][0] != "major" || len(got["침대"]) != 2 {
		t.Fatalf("terms = %v err=%v", got, err)
	}
}

func TestLoadTermsRejectsATermWithoutACategory(t *testing.T) {
	if _, err := LoadTerms(write(t, "냉장고: []\n")); err == nil {
		t.Fatal("a term that points nowhere must be an error")
	}
}

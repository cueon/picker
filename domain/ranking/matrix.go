package ranking

import (
	"strings"

	"picklist/domain/match"
)

// Surface is one AI service the index asks, with the weight its answers have in the score.
type Surface struct {
	ModelID string  `json:"model_id"`
	Name    string  `json:"name"`
	Role    string  `json:"role"` // "scored" counts toward the rank; "observed" is only watched
	Weight  float64 `json:"weight"`
}

// Cell is what one AI service did for one brand: how many of its answers
// named the brand, out of how many it gave for the category.
type Cell struct {
	ModelID  string `json:"model_id"`
	Trials   int    `json:"trials"`
	Mentions int    `json:"mentions"`
}

// MatrixRow is one brand of the matrix, with one cell per surface in the
// order of Matrix.Surfaces.
type MatrixRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Cells []Cell `json:"cells"`
}

// Matrix is the response of the matrix route: for the top brands of a
// category, what each AI service said over the last four weeks.
type Matrix struct {
	Window struct {
		ToWeek string `json:"to_week"` // the newest week the numbers cover (a Sunday)
	} `json:"window"`
	Surfaces []Surface   `json:"surfaces"`
	Rows     []MatrixRow `json:"rows"`
}

// Agreement is how many of the scored AI services name a brand at all, and the
// numbers behind it. Cells follow Agreements.AIs.
type Agreement struct {
	Count int    `json:"count"` // AI services with at least one mention
	Total int    `json:"total"` // scored AI services
	Cells []Cell `json:"cells"`
}

// AI is a scored AI service as it is shown on screen.
type AI struct {
	ModelID string `json:"modelId"`
	Label   string `json:"label"`
}

// Label is a short Korean name for a surface. Surfaces are matched by the
// start of their model id so a new model version keeps its label, and an
// unknown one falls back to the name the source gives.
func (s Surface) Label() string {
	known := []struct{ prefix, label string }{
		{"openai/", "ChatGPT"},
		{"anthropic/", "Claude"},
		{"google/gemini", "Gemini"},
		{"serpapi/google-ai-overview", "구글 AI 개요"},
		{"serpapi/naver-ai-overview", "네이버 AI 브리핑"},
		{"serpapi/naver-ai-mode", "네이버 AI탭"},
	}
	for _, k := range known {
		if strings.HasPrefix(s.ModelID, k.prefix) {
			return k.label
		}
	}
	return s.Name
}

// AIs lists the scored surfaces in matrix order.
func (m Matrix) AIs() []AI {
	var out []AI
	for _, s := range m.Surfaces {
		if s.Role == "scored" {
			out = append(out, AI{ModelID: s.ModelID, Label: s.Label()})
		}
	}
	return out
}

// For returns the agreement for a brand name, matched the way brand names are
// matched everywhere else (spacing and case do not matter). It is false when
// the brand is not among the matrix rows or the matrix has no scored surface.
func (m Matrix) For(name string) (Agreement, bool) {
	ais := m.AIs()
	if len(ais) == 0 {
		return Agreement{}, false
	}
	want := match.Key(name)
	for _, row := range m.Rows {
		if match.Key(row.Name) != want {
			continue
		}
		byModel := make(map[string]Cell, len(row.Cells))
		for _, c := range row.Cells {
			byModel[c.ModelID] = c
		}
		a := Agreement{Total: len(ais)}
		for _, ai := range ais {
			c := byModel[ai.ModelID] // a missing cell counts as no mention
			c.ModelID = ai.ModelID
			a.Cells = append(a.Cells, c)
			if c.Mentions > 0 {
				a.Count++
			}
		}
		return a, true
	}
	return Agreement{}, false
}

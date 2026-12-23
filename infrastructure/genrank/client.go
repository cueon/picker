// Package genrank is the HTTP client for the GenRank.com ranking API.
//
// The response shape below comes from the public example
// (GET /api/v2/categories/{slug}/rankings?language=ko). Fields the example does
// not show are kept in the raw payload that the collector stores unchanged.
package genrank

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"picker/domain/place"
	"picker/domain/ranking"
)

type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Rankings returns the parsed rankings and the untouched response body.
func (c *Client) Rankings(ctx context.Context, slug string) (ranking.Category, []byte, error) {
	// limit=100 is the most one request returns, for the same one request.
	u := fmt.Sprintf("%s/api/v2/categories/%s/rankings?language=ko&limit=100", c.BaseURL, url.PathEscape(slug))
	body, err := c.get(ctx, u)
	if err != nil {
		return ranking.Category{}, nil, err
	}
	parsed, err := Parse(body)
	return parsed, body, err
}

// RankingsIn returns the first `limit` places of a category as the AI services
// answer in another language ("ja"). The weeks and the method can differ from
// the Korean ones, which is why the page that shows it says so. One call.
func (c *Client) RankingsIn(ctx context.Context, slug, language string, limit int) (ranking.Category, []byte, error) {
	u := fmt.Sprintf("%s/api/v2/categories/%s/rankings?language=%s&limit=%d", c.BaseURL, url.PathEscape(slug), url.QueryEscape(language), limit)
	body, err := c.get(ctx, u)
	if err != nil {
		return ranking.Category{}, nil, err
	}
	parsed, err := Parse(body)
	return parsed, body, err
}

func Parse(body []byte) (ranking.Category, error) {
	var out ranking.Category
	if err := json.Unmarshal(body, &out); err != nil {
		return ranking.Category{}, fmt.Errorf("genrank: parse response: %w", err)
	}
	return out, nil
}

// Matrix returns the matrix of a category: what each AI service said about the
// top brands over the last four weeks. It also returns the untouched body.
func (c *Client) Matrix(ctx context.Context, key string) (ranking.Matrix, []byte, error) {
	u := fmt.Sprintf("%s/api/v2/categories/%s/matrix?language=ko&limit=%d", c.BaseURL, url.PathEscape(key), matrixRows)
	body, err := c.get(ctx, u)
	if err != nil {
		return ranking.Matrix{}, nil, err
	}
	m, err := ParseMatrix(body)
	return m, body, err
}

// matrixRows is how many brands one matrix call returns (the API allows 50);
// the category page shows twenty.
const matrixRows = 30

func ParseMatrix(body []byte) (ranking.Matrix, error) {
	var m ranking.Matrix
	if err := json.Unmarshal(body, &m); err != nil {
		return ranking.Matrix{}, fmt.Errorf("genrank: parse matrix: %w", err)
	}
	return m, nil
}

// questionRows is how many questions of one category are asked for; a category has about a dozen.
const questionRows = 50

// Questions downloads the questions the AI services were asked about a category
// (and its subcategories). One call.
func (c *Client) Questions(ctx context.Context, key string) ([]string, error) {
	u := fmt.Sprintf("%s/api/v2/categories/%s/questions?language=ko&limit=%d", c.BaseURL, url.PathEscape(key), questionRows)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return ParseQuestions(body)
}

// ParseQuestions reads the questions route's response: the text of each question.
func ParseQuestions(body []byte) ([]string, error) {
	var resp struct {
		Questions []struct {
			Text string `json:"text"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("genrank: parse questions: %w", err)
	}
	out := make([]string, 0, len(resp.Questions))
	for _, q := range resp.Questions {
		if t := strings.TrimSpace(q.Text); t != "" {
			out = append(out, t)
		}
	}
	return out, nil
}

// CategoryList returns the raw response of the category list route: every
// category with its place in the tree and its top three brands. One call.
func (c *Client) CategoryList(ctx context.Context) ([]byte, error) {
	return c.get(ctx, c.BaseURL+"/api/v2/categories?language=ko&limit=1000")
}

// Categories lists every category the API knows.
func (c *Client) Categories(ctx context.Context) ([]ranking.CategoryRef, error) {
	body, err := c.CategoryList(ctx)
	if err != nil {
		return nil, err
	}
	return ParseCategories(body)
}

// SearchCategories asks the API which categories fit words that appear in the
// names or in the questions asked about them ("냉장고" finds "대형 가전").
func (c *Client) SearchCategories(ctx context.Context, q string) ([]ranking.CategoryRef, error) {
	u := fmt.Sprintf("%s/api/v2/categories?language=ko&limit=6&q=%s", c.BaseURL, url.QueryEscape(q))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return ParseCategories(body)
}

// ParseCategories reads the category list route's response.
func ParseCategories(body []byte) ([]ranking.CategoryRef, error) {
	var list ranking.CategoryList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("genrank: parse categories: %w", err)
	}
	return list.Categories, nil
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, limitError(resp, body)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("genrank: GET %s returned %d", u, resp.StatusCode)
	}
	return body, nil
}

// limitError reads a 429: QUOTA_EXCEEDED means the day or month is used up,
// anything else is the per-minute limit. Retry-After says how long to wait.
func limitError(resp *http.Response, body []byte) error {
	var parsed struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &parsed)
	wait := time.Minute
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		wait = time.Duration(seconds) * time.Second
	}
	return &ranking.LimitError{Quota: parsed.Code == "QUOTA_EXCEEDED", RetryAfter: wait}
}

// PlaceBoard reads the result of a regional question ("places-cafes--seoul-seocho")
// and keeps the `top` places. It counts one question toward the key's quota.
func (c *Client) PlaceBoard(ctx context.Context, slug string, top int) (place.Board, error) {
	u := fmt.Sprintf("%s/api/v2/questions/results?slugs=%s&language=ko", c.BaseURL, url.QueryEscape(slug))
	body, err := c.get(ctx, u)
	if err != nil {
		return place.Board{}, err
	}
	return ParsePlace(body, top)
}

// ParsePlace reads the questions/results response of one regional question.
func ParsePlace(body []byte, top int) (place.Board, error) {
	var resp struct {
		Results []struct {
			Question struct {
				Slug string `json:"slug"`
				Text string `json:"text"`
			} `json:"question"`
			WeekStart string `json:"week_start"`
			Cells4w   struct {
				From  string `json:"from_week"`
				To    string `json:"to_week"`
				Cells []struct {
					EntityID string   `json:"entity_id"`
					ModelID  string   `json:"model_id"`
					Trials   int      `json:"trials"`
					Mentions int      `json:"mentions"`
					MeanRank *float64 `json:"mean_rank"`
				} `json:"cells"`
			} `json:"cells_4w"`
			Entities []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"entities"`
			Responses []struct {
				ModelID  string `json:"model_id"`
				Status   string `json:"status"`
				Entities []struct {
					ID   string `json:"id"`
					Role string `json:"role"`
				} `json:"entities"`
			} `json:"responses"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return place.Board{}, fmt.Errorf("genrank: parse question result: %w", err)
	}
	if len(resp.Results) == 0 {
		return place.Board{}, fmt.Errorf("genrank: no result for the question")
	}
	r := resp.Results[0]
	in := place.Input{Slug: r.Question.Slug, Question: r.Question.Text, Week: r.WeekStart, From: r.Cells4w.From, To: r.Cells4w.To}
	for _, e := range r.Entities {
		in.Entities = append(in.Entities, place.Entity{ID: e.ID, Name: strings.TrimSpace(e.Name)})
	}
	for _, x := range r.Responses {
		if x.Status != "ok" {
			continue
		}
		resp := place.Response{Model: x.ModelID}
		for _, e := range x.Entities {
			if e.Role == "answer" {
				resp.Named = append(resp.Named, e.ID)
			}
		}
		in.Responses = append(in.Responses, resp)
	}
	for _, c := range r.Cells4w.Cells {
		cell := place.Cell{EntityID: c.EntityID, Model: c.ModelID, Trials: c.Trials, Mentions: c.Mentions}
		if c.MeanRank != nil {
			cell.MeanRank = *c.MeanRank
		}
		in.Cells = append(in.Cells, cell)
	}
	return place.Summarize(in, top), nil
}

// PublishedPlaces lists, for each region, the kinds of place whose regional
// question the public site shows. One call.
func (c *Client) PublishedPlaces(ctx context.Context) (map[string][]string, error) {
	body, err := c.get(ctx, c.BaseURL+"/api/v2/regions?language=ko")
	if err != nil {
		return nil, err
	}
	return ParsePublished(body)
}

// ParsePublished reads the regions response into region slug to published leaf keys.
func ParsePublished(body []byte) (map[string][]string, error) {
	var resp struct {
		Regions []struct {
			Slug   string `json:"slug"`
			Leaves []struct {
				Key       string `json:"key"`
				Published bool   `json:"published"`
			} `json:"leaves"`
		} `json:"regions"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("genrank: parse regions: %w", err)
	}
	out := map[string][]string{}
	for _, r := range resp.Regions {
		for _, l := range r.Leaves {
			if l.Published {
				out[r.Slug] = append(out[r.Slug], l.Key)
			}
		}
	}
	return out, nil
}

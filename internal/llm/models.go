package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
)

// CatalogModel is an entry in an OpenAI-compatible model catalog.
type CatalogModel struct {
	ID            string `json:"id"`
	ContextWindow int    `json:"context_window,omitempty"`
	ContextLength int    `json:"context_length,omitempty"`
	TopProvider   struct {
		ContextLength int `json:"context_length,omitempty"`
	} `json:"top_provider,omitempty"`
}

// ListModels reads the provider catalog without generating content.
func (c *Client) ListModels(ctx context.Context, ep Endpoint) ([]CatalogModel, error) {
	base := strings.TrimRight(ep.BaseURL, "/")
	base = strings.TrimSuffix(base, "/models")
	base = strings.TrimSuffix(strings.TrimSuffix(base, "/chat/completions"), "/images/generations")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, &Error{Code: "bad_request", Message: err.Error()}
	}
	req.Header.Set("Accept", "application/json")
	if ep.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return nil, statusError(resp.StatusCode, raw)
	}
	var catalog struct {
		Data []CatalogModel `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&catalog); err != nil || catalog.Data == nil {
		return nil, &Error{Code: "unavailable", Message: "invalid model catalog"}
	}
	items := []CatalogModel{}
	seen := map[string]bool{}
	for _, m := range catalog.Data {
		m.ID = strings.TrimSpace(m.ID)
		// Prefer a provider-specific limit when the catalog offers one.
		for _, size := range []int{m.TopProvider.ContextLength, m.ContextWindow, m.ContextLength} {
			if size >= 1024 && size <= 10000000 {
				m.ContextWindow = size
				break
			}
		}
		if m.ContextWindow < 1024 || m.ContextWindow > 10000000 {
			m.ContextWindow = 0
		}
		if m.ID != "" && !seen[m.ID] {
			seen[m.ID] = true
			items = append(items, m)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

// CheckModel checks the catalog without generating a paid image.
func (c *Client) CheckModel(ctx context.Context, ep Endpoint) error {
	items, err := c.ListModels(ctx, ep)
	if err != nil {
		return err
	}
	for _, m := range items {
		if m.ID == ep.Model {
			return nil
		}
	}
	return &Error{Code: "bad_request", Message: "渠道模型列表中没有 " + ep.Model}
}

package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// CheckModel checks the provider's catalog without generating a paid image
// or sending an image model a chat-completions request.
func (c *Client) CheckModel(ctx context.Context, ep Endpoint) error {
	base := strings.TrimRight(ep.BaseURL, "/")
	base = strings.TrimSuffix(strings.TrimSuffix(base, "/chat/completions"), "/images/generations")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return &Error{Code: "bad_request", Message: err.Error()}
	}
	req.Header.Set("Accept", "application/json")
	if ep.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return statusError(resp.StatusCode, raw)
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&catalog); err != nil {
		return &Error{Code: "unavailable", Message: "invalid model catalog"}
	}
	for _, model := range catalog.Data {
		if model.ID == ep.Model {
			return nil
		}
	}
	return &Error{Code: "bad_request", Message: "渠道模型列表中没有 " + ep.Model}
}

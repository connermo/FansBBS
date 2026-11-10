package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const MaxGeneratedImageBytes = 20 << 20

type GeneratedImage struct {
	Data []byte
	URL  string
}

// GenerateImage uses the provider's image endpoint, or Gemini's native
// generateContent endpoint. Provider credentials never go to image URLs.
func (c *Client) GenerateImage(ctx context.Context, ep Endpoint, prompt string) (*GeneratedImage, error) {
	base := strings.TrimRight(ep.BaseURL, "/")
	endpoint := base + "/images/generations"
	var body any = map[string]any{"model": ep.Model, "prompt": prompt, "n": 1, "size": "1024x1024"}
	gemini := strings.HasPrefix(ep.Model, "gemini-")
	if gemini {
		endpoint = strings.TrimSuffix(base, "/v1") + "/v1beta/models/" + url.PathEscape(ep.Model) + ":generateContent"
		body = map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": prompt}}}}, "generationConfig": map[string]any{"responseModalities": []string{"IMAGE"}, "imageConfig": map[string]any{"aspectRatio": "1:1", "imageSize": "1K"}}}
	} else if strings.Contains(ep.Model, "seedream") {
		body = map[string]any{"model": ep.Model, "prompt": prompt, "n": 1, "size": "2K", "response_format": "b64_json", "stream": false, "watermark": false}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, &Error{Code: "bad_request", Message: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
		if gemini {
			req.Header.Set("x-goog-api-key", ep.APIKey)
		}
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
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		} `json:"data"`
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text   string `json:"text"`
					Inline struct {
						Data string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return nil, &Error{Code: "unavailable", Message: "invalid image response"}
	}
	encoded, remote := "", ""
	if len(out.Data) > 0 {
		encoded, remote = out.Data[0].B64, out.Data[0].URL
	}
	for _, candidate := range out.Candidates {
		for _, part := range candidate.Content.Parts {
			if part.Inline.Data != "" {
				encoded = part.Inline.Data
				break
			}
			// Some compatible gateways wrap Gemini's image in a Markdown
			// data URI instead of inlineData. Keep only the image bytes.
			if data := imageDataFromText(part.Text); data != "" {
				encoded = data
				break
			}
		}
		if encoded != "" {
			break
		}
	}
	if encoded != "" {
		if strings.HasPrefix(encoded, "data:") {
			_, encoded, _ = strings.Cut(encoded, ",")
		}
		if len(encoded) > base64.StdEncoding.EncodedLen(MaxGeneratedImageBytes) {
			return nil, &Error{Code: "bad_request", Message: "生成的图片超过 20 MB"}
		}
		picture, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(picture) == 0 {
			return nil, &Error{Code: "unavailable", Message: "invalid image encoding"}
		}
		return &GeneratedImage{Data: picture}, nil
	}
	if remote != "" {
		return &GeneratedImage{URL: remote}, nil
	}
	return nil, &Error{Code: "bad_request", Message: "模型没有返回图片，请调整描述后再试"}
}

func imageDataFromText(text string) string {
	_, tail, found := strings.Cut(text, "data:image/")
	if !found {
		return ""
	}
	kind, encoded, found := strings.Cut(tail, ",")
	if !found || (kind != "png;base64" && kind != "jpeg;base64" && kind != "webp;base64") {
		return ""
	}
	if end := strings.IndexAny(encoded, ")\"' \t\r\n"); end >= 0 {
		encoded = encoded[:end]
	}
	return encoded
}

package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGenerateImageProviders(t *testing.T) {
	for _, model := range []string{"gpt-image-2.5-sunburst", "doubao-seedream-5-0-pro", "gemini-3.1-flash-image"} {
		t.Run(model, func(t *testing.T) {
			encoded := base64.StdEncoding.EncodeToString([]byte("sample-image-bytes"))
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-key" {
					t.Errorf("unexpected image request %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				response := map[string]any{"data": []any{map[string]any{"b64_json": encoded}}}
				if model == "gemini-3.1-flash-image" {
					if r.URL.Path != "/v1beta/models/"+model+":generateContent" || r.Header.Get("x-goog-api-key") != "test-key" {
						t.Errorf("wrong Gemini endpoint %s", r.URL.Path)
					}
					contents, ok := body["contents"].([]any)
					if !ok || len(contents) != 1 {
						t.Errorf("missing Gemini contents: %v", body)
					}
					response = map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": "Here it is"}, map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": encoded}}}}}}}
				} else {
					if r.URL.Path != "/v1/images/generations" || body["model"] != model || body["prompt"] != "test prompt" || body["n"] != float64(1) {
						t.Errorf("wrong Images payload: %v", body)
					}
					if model == "doubao-seedream-5-0-pro" && (body["size"] != "2K" || body["response_format"] != "b64_json" || body["watermark"] != false) {
						t.Errorf("wrong Seedream options: %v", body)
					}
				}
				json.NewEncoder(w).Encode(response)
			}))
			defer srv.Close()
			picture, err := (&Client{HTTP: srv.Client()}).GenerateImage(context.Background(), Endpoint{BaseURL: srv.URL + "/v1/", Model: model, APIKey: "test-key"}, "test prompt")
			if err != nil || string(picture.Data) != "sample-image-bytes" {
				t.Fatalf("image=%v err=%v", picture, err)
			}
		})
	}
}

func TestGenerateImageResponses(t *testing.T) {
	for _, tt := range []struct {
		name, body, code string
		status           int
	}{
		{"url", `{"data":[{"url":"https://images.example/picture.png"}]}`, "", 200},
		{"empty", `{"data":[]}`, "bad_request", 200},
		{"bad encoding", `{"data":[{"b64_json":"%%%%"}]}`, "unavailable", 200},
		{"malformed", `<html>upstream failure</html>`, "unavailable", 200},
		{"quota", `{"error":{"message":"quota exceeded"}}`, "rate_limited", 429},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tt.status); w.Write([]byte(tt.body)) }))
			defer srv.Close()
			picture, err := (&Client{HTTP: srv.Client()}).GenerateImage(context.Background(), Endpoint{BaseURL: srv.URL, Model: "gpt-image-2.5-sunburst"}, "prompt")
			if tt.code == "" {
				if err != nil || picture.URL != "https://images.example/picture.png" {
					t.Fatalf("image=%v err=%v", picture, err)
				}
				return
			}
			var e *Error
			if !errors.As(err, &e) || e.Code != tt.code {
				t.Fatalf("got %v want %s", err, tt.code)
			}
		})
	}
}

func TestGenerateGeminiGatewayImage(t *testing.T) {
	// The deployed gateway returns a data URI in a text part, unlike
	// Google's native inlineData response. It must still yield image bytes.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": "![image](data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("png-bytes")) + ")"}}}}}})
	}))
	defer srv.Close()
	picture, err := (&Client{HTTP: srv.Client()}).GenerateImage(context.Background(), Endpoint{BaseURL: srv.URL + "/v1", Model: "gemini-3.1-flash-image-preview"}, "cat")
	if err != nil || string(picture.Data) != "png-bytes" {
		t.Fatalf("image=%v err=%v", picture, err)
	}
}

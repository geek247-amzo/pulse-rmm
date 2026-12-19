package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type localTransportTest func(*http.Request) (*http.Response, error)

func (f localTransportTest) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLocalProviders(t *testing.T) {
	original := localClient.Transport
	defer func() { localClient.Transport = original }()
	for provider, host := range map[string]string{"lmstudio": "127.0.0.1:1234", "ollama": "127.0.0.1:11434"} {
		t.Run(provider, func(t *testing.T) {
			localClient.Transport = localTransportTest(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != host || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected destination or credential")
				}
				payload := "{\"data\":[{\"id\":\"org/chat:7b\"},{\"id\":\"org/chat:7b\"}]}"
				switch r.URL.Path {
				case "/v1/models":
					if r.Method != "GET" {
						t.Fatal("models method")
					}
				case "/v1/chat/completions":
					var req struct {
						Model    string
						Messages []struct{ Role, Content string }
					}
					if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "org/chat:7b" || len(req.Messages) != 2 || req.Messages[1].Content != "fixture" {
						t.Fatal("wrong chat request")
					}
					payload = "{\"choices\":[{\"message\":{\"content\":\"success\"}}]}"
				default:
					t.Fatal(r.URL.Path)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})
			s := &platformSettings{values: platformValues{Provider: "api_key", OpenAIKey: "fixture"}}
			r := httptest.NewRequest("GET", "/api/settings/openai/models?provider="+provider, nil)
			r = r.WithContext(context.WithValue(r.Context(), principalKey{}, Principal{Role: "owner"}))
			w := httptest.NewRecorder()
			s.listOpenAIModels(w, r, &Config{})
			if w.Code != 200 || strings.Count(w.Body.String(), "org/chat:7b") != 1 {
				t.Fatal(w.Body.String())
			}
			cfg := platformValues{Provider: provider, Model: "org/chat:7b"}
			if !cfg.aiReady() {
				t.Fatal("unexpected cloud key requirement")
			}
			cfg.OpenAIKey = "fixture"
			answer, err := runConfiguredAI(context.Background(), cfg, "system", "fixture", 150)
			if err != nil || answer != "success" {
				t.Fatalf("chat failed: %v", err)
			}
		})
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

func localEndpoint(provider string) string {
	switch provider {
	case "lmstudio":
		return "http://127.0.0.1:1234/v1"
	case "ollama":
		return "http://127.0.0.1:11434/v1"
	}
	return ""
}

func (s platformValues) aiReady() bool {
	switch s.Provider {
	case "codex":
		return s.Codex != nil
	case "api_key", "":
		return s.OpenAIKey != ""
	default:
		return localEndpoint(s.Provider) != "" && s.Model != ""
	}
}

// Never use the host proxy, cloud credentials or redirects for local inference.
var localClient = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second}, Timeout: 85 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func localRequest(ctx context.Context, provider, path string, payload, result any) error {
	base := localEndpoint(provider)
	if base == "" {
		return errors.New("unknown local provider")
	}
	method := http.MethodGet
	var body io.Reader
	if payload != nil {
		method = http.MethodPost
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := localClient.Do(req)
	if err != nil {
		return fmt.Errorf("Cannot connect to %s on the PulseRMM host. Start the local model server and refresh.", base)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Local model server at %s returned HTTP %d.", base, resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(result); err != nil {
		return errors.New("Invalid response from local model server.")
	}
	return nil
}

func listLocalModels(w http.ResponseWriter, r *http.Request, provider string) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := localRequest(ctx, provider, "/models", nil, &result); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	seen := map[string]bool{}
	models := []string{}
	for _, item := range result.Data {
		if modelName.MatchString(item.ID) && !seen[item.ID] {
			models = append(models, item.ID)
			seen[item.ID] = true
		}
	}
	sort.Strings(models)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string][]string{"models": models})
}

func localChat(ctx context.Context, s platformValues, instructions, input string, maxOutput int, images ...string) (string, error) {
	var content any = input
	if len(images) > 0 && images[0] != "" {
		content = []any{map[string]string{"type": "text", "text": input}, map[string]any{"type": "image_url", "image_url": map[string]string{"url": images[0]}}}
	}
	payload := map[string]any{"model": s.Model, "stream": false, "max_tokens": maxOutput, "messages": []map[string]any{{"role": "system", "content": instructions}, {"role": "user", "content": content}}}
	var result struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := localRequest(ctx, s.Provider, "/chat/completions", payload, &result); err != nil {
		return "", err
	}
	if len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", errors.New("local model returned no text")
	}
	return result.Choices[0].Message.Content, nil
}

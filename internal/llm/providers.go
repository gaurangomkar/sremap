package llm

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// OpenAI talks to the chat completions API. Anything that speaks the same
// API (vLLM, LM Studio, OpenRouter) works through OPENAI_BASE_URL.
type OpenAI struct {
	BaseURL, Key, Model string
	HTTP                *http.Client
}

func (o *OpenAI) Name() string { return "openai" }

func (o *OpenAI) Complete(ctx context.Context, system, user string) (string, error) {
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	var out struct {
		Choices []struct {
			Message msg `json:"message"`
		} `json:"choices"`
	}
	body := map[string]any{
		"model":       o.Model,
		"messages":    []msg{{"system", system}, {"user", user}},
		"temperature": 0.2,
	}
	if err := postJSON(ctx, o.HTTP, o.BaseURL+"/chat/completions", map[string]string{"Authorization": "Bearer " + o.Key}, body, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("openai: empty response")
	}
	return out.Choices[0].Message.Content, nil
}

// Anthropic talks to the Messages API.
type Anthropic struct {
	BaseURL, Key, Model string
	HTTP                *http.Client
}

func (a *Anthropic) Name() string { return "anthropic" }

func (a *Anthropic) Complete(ctx context.Context, system, user string) (string, error) {
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	body := map[string]any{
		"model":      a.Model,
		"max_tokens": 4096,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": user}},
	}
	headers := map[string]string{"x-api-key": a.Key, "anthropic-version": "2023-06-01"}
	if err := postJSON(ctx, a.HTTP, a.BaseURL+"/v1/messages", headers, body, &out); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			sb.WriteString(c.Text)
		}
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("anthropic: empty response")
	}
	return sb.String(), nil
}

// Ollama talks to a local Ollama server.
type Ollama struct {
	BaseURL, Model string
	HTTP           *http.Client
}

func (o *Ollama) Name() string { return "ollama" }

func (o *Ollama) Complete(ctx context.Context, system, user string) (string, error) {
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	body := map[string]any{
		"model":  o.Model,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"options": map[string]any{"temperature": 0.2},
	}
	if err := postJSON(ctx, o.HTTP, o.BaseURL+"/api/chat", nil, body, &out); err != nil {
		return "", err
	}
	if out.Message.Content == "" {
		return "", fmt.Errorf("ollama: empty response")
	}
	return out.Message.Content, nil
}

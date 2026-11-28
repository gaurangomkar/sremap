// Package llm is the optional prose step. A Provider only rewrites the
// runbook text that sremap already generated; it never sees the code and
// its output is thrown away if it adds a citation that was not in the input.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Provider completes a single prompt.
type Provider interface {
	Name() string
	Complete(ctx context.Context, system, user string) (string, error)
}

// Config picks and configures a provider.
type Config struct {
	Provider string // none, openai, anthropic, ollama
	Model    string
	// HTTPClient is used for requests. Nil means a client with a 120s timeout.
	HTTPClient *http.Client
}

// Default models, used when --model is not given. Override with --model
// when these go stale.
var defaultModels = map[string]string{
	"openai":    "gpt-4.1-mini",
	"anthropic": "claude-sonnet-4-5",
	"ollama":    "llama3.1",
}

// New returns the provider for cfg, or nil for "none" or "".
func New(cfg Config) (Provider, error) {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 120 * time.Second}
	}
	model := cfg.Model
	if model == "" {
		model = defaultModels[cfg.Provider]
	}
	switch cfg.Provider {
	case "", "none":
		return nil, nil
	case "openai":
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			return nil, fmt.Errorf("--llm=openai needs OPENAI_API_KEY")
		}
		base := envOr("OPENAI_BASE_URL", "https://api.openai.com/v1")
		return &OpenAI{BaseURL: base, Key: key, Model: model, HTTP: hc}, nil
	case "anthropic":
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" {
			return nil, fmt.Errorf("--llm=anthropic needs ANTHROPIC_API_KEY")
		}
		base := envOr("ANTHROPIC_BASE_URL", "https://api.anthropic.com")
		return &Anthropic{BaseURL: base, Key: key, Model: model, HTTP: hc}, nil
	case "ollama":
		base := envOr("OLLAMA_HOST", "http://localhost:11434")
		if !strings.Contains(base, "://") {
			base = "http://" + base
		}
		return &Ollama{BaseURL: base, Model: model, HTTP: hc}, nil
	}
	return nil, fmt.Errorf("unknown --llm %q (want none, openai, anthropic or ollama)", cfg.Provider)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return strings.TrimSuffix(v, "/")
	}
	return d
}

// postJSON sends body as JSON and decodes the response into out.
func postJSON(ctx context.Context, hc *http.Client, url string, headers map[string]string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300] + "..."
		}
		return fmt.Errorf("%s returned %s: %s", url, resp.Status, msg)
	}
	return json.Unmarshal(data, out)
}

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/render"
)

func TestNewNone(t *testing.T) {
	for _, name := range []string{"", "none"} {
		p, err := New(Config{Provider: name})
		if err != nil || p != nil {
			t.Errorf("New(%q) = %v, %v", name, p, err)
		}
	}
	if _, err := New(Config{Provider: "gpt"}); err == nil {
		t.Error("unknown provider should fail")
	}
}

func TestNewNeedsKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := New(Config{Provider: "openai"}); err == nil {
		t.Error("openai without key should fail")
	}
	if _, err := New(Config{Provider: "anthropic"}); err == nil {
		t.Error("anthropic without key should fail")
	}
}

func TestOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("bad request %s %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var body struct {
			Model    string `json:"model"`
			Messages []struct{ Role, Content string }
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Model != "m" || len(body.Messages) != 2 || body.Messages[0].Role != "system" {
			t.Errorf("bad body %+v", body)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("OPENAI_API_KEY", "k")
	t.Setenv("OPENAI_BASE_URL", srv.URL+"/v1")
	p, err := New(Config{Provider: "openai", Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Complete(context.Background(), "sys", "user")
	if err != nil || got != "hi" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestAnthropic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("bad request %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"hello "},{"type":"text","text":"there"}]}`))
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_API_KEY", "k")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	p, _ := New(Config{Provider: "anthropic"})
	got, err := p.Complete(context.Background(), "sys", "user")
	if err != nil || got != "hello there" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/chat" || body["stream"] != false {
			t.Errorf("bad request %s %v", r.URL.Path, body["stream"])
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"}}`))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(srv.URL, "http://"))
	p, _ := New(Config{Provider: "ollama"})
	got, err := p.Complete(context.Background(), "sys", "user")
	if err != nil || got != "ok" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"bad key"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	p := &OpenAI{BaseURL: srv.URL, Key: "k", Model: "m", HTTP: srv.Client()}
	if _, err := p.Complete(context.Background(), "s", "u"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v", err)
	}
}

type fake struct {
	reply func(user string) (string, error)
}

func (f fake) Name() string { return "fake" }
func (f fake) Complete(_ context.Context, _, user string) (string, error) {
	return f.reply(user)
}

const body = "Hit the route.\n\n- `curl -fsS http://<host>:<port>/-/healthy` ([httpserver/httpserver.go:51](https://github.com/x/y/blob/abc/httpserver/httpserver.go#L51))\n"

func TestPolishKeepsGoodRewrite(t *testing.T) {
	p := fake{func(string) (string, error) {
		return "```markdown\nCheck liveness \u2014 run this:\n\n- `curl -fsS http://<host>:<port>/-/healthy` ([httpserver/httpserver.go:51](https://github.com/x/y/blob/abc/httpserver/httpserver.go#L51))\n```", nil
	}}
	out, warns := Polish(context.Background(), p, []render.Section{{Title: "Is it up?", Body: body}})
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if strings.Contains(out[0].Body, "\u2014") || strings.Contains(out[0].Body, "```") {
		t.Errorf("not cleaned: %q", out[0].Body)
	}
	if !strings.HasPrefix(out[0].Body, "Check liveness, run this") {
		t.Errorf("body = %q", out[0].Body)
	}
}

func TestPolishRejectsInventedCitation(t *testing.T) {
	p := fake{func(string) (string, error) {
		return body + "- Also check [db.go:9](https://github.com/x/y/blob/abc/db.go#L9)\n", nil
	}}
	out, warns := Polish(context.Background(), p, []render.Section{{Title: "Is it up?", Body: body}})
	if out[0].Body != body || len(warns) != 1 || !strings.Contains(warns[0], "not in the input") {
		t.Errorf("body %q warns %v", out[0].Body, warns)
	}
}

func TestPolishRejectsDroppedCitation(t *testing.T) {
	p := fake{func(string) (string, error) { return "Check the health route.", nil }}
	out, warns := Polish(context.Background(), p, []render.Section{{Title: "x", Body: body}})
	if out[0].Body != body || len(warns) != 1 {
		t.Errorf("body %q warns %v", out[0].Body, warns)
	}
}

func TestPolishRejectsInventedCommand(t *testing.T) {
	p := fake{func(string) (string, error) { return body + "\nThen run `kubectl rollout restart deploy/am`.\n", nil }}
	_, warns := Polish(context.Background(), p, []render.Section{{Title: "x", Body: body}})
	if len(warns) != 1 || !strings.Contains(warns[0], "added code") {
		t.Errorf("warns %v", warns)
	}
}

func TestPolishProviderError(t *testing.T) {
	p := fake{func(string) (string, error) { return "", errors.New("boom") }}
	out, warns := Polish(context.Background(), p, []render.Section{{Title: "x", Body: body}})
	if out[0].Body != body || len(warns) != 1 {
		t.Errorf("body %q warns %v", out[0].Body, warns)
	}
}

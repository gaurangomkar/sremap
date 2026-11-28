package render

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

var update = flag.Bool("update", false, "rewrite golden files")

func loc(file string, line int) inventory.Location { return inventory.Location{File: file, Line: line} }

func sample() *inventory.Inventory {
	d := inventory.Declared
	h := inventory.Heuristic
	inv := &inventory.Inventory{
		Tool: "sremap", Version: "v0.0.0-test", Service: "shop", Root: "shop",
		RepoURL: "https://github.com/acme/shop", Commit: "0123456789abcdef0123456789abcdef01234567",
		Languages: map[string]int{"Go": 4},
		Facts: []inventory.Fact{
			{Kind: inventory.KindEntrypoint, Category: "main", Name: "cmd/shop", Detail: "func main", Location: loc("cmd/shop/main.go", 10), Package: "cmd/shop", Confidence: d},
			{Kind: inventory.KindListener, Category: "http", Name: "{cfg.Addr}", Detail: "http.Server.Addr", Location: loc("cmd/shop/main.go", 20), Package: "cmd/shop", Confidence: d, Attrs: map[string]string{"dynamic": "true"}},
			{Kind: inventory.KindEndpoint, Category: "http", Name: "/healthz", Detail: "GET /healthz", Location: loc("cmd/shop/main.go", 22), Package: "cmd/shop", Confidence: h, Attrs: map[string]string{"role": "health", "method": "GET"}},
			{Kind: inventory.KindEndpoint, Category: "http", Name: "/metrics", Location: loc("cmd/shop/main.go", 23), Package: "cmd/shop", Confidence: d, Attrs: map[string]string{"role": "metrics"}},
			{Kind: inventory.KindEndpoint, Category: "http", Name: "/orders/{id}", Location: loc("api/api.go", 30), Package: "api", Confidence: h, Attrs: map[string]string{"role": "api", "method": "GET"}},
			{Kind: inventory.KindDependency, Category: "postgres", Name: "lib/pq", Detail: "github.com/lib/pq", Location: loc("store/db.go", 5), Package: "store", Confidence: d},
			{Kind: inventory.KindDependency, Category: "http", Name: "https://payments.example.com/v1/charge", Detail: "http.NewRequest", Location: loc("pay/pay.go", 40), Package: "pay", Confidence: d},
			{Kind: inventory.KindDependency, Category: "http", Name: "{u}", Detail: "http.NewRequest", Location: loc("pay/hooks.go", 12), Package: "pay", Confidence: d, Attrs: map[string]string{"dynamic": "true"}},
			{Kind: inventory.KindResilience, Category: "timeout", Name: "3 * time.Second", Detail: "http.Client.Timeout", Location: loc("pay/pay.go", 20), Package: "pay", Confidence: d},
			{Kind: inventory.KindConfig, Category: "flag", Name: "listen", Detail: "Address | port", Location: loc("cmd/shop/main.go", 12), Package: "cmd/shop", Confidence: d, Attrs: map[string]string{"default": `":8080"`}},
			{Kind: inventory.KindConfig, Category: "env", Name: "DATABASE_URL", Detail: "os.Getenv", Location: loc("store/db.go", 9), Package: "store", Confidence: d},
			{Kind: inventory.KindConfig, Category: "env", Name: "DATABASE_URL", Detail: "os.Getenv", Location: loc("cmd/shop/main.go", 14), Package: "cmd/shop", Confidence: d},
			{Kind: inventory.KindConfig, Category: "feature-flag", Name: "new-checkout", Detail: "BooleanValue", Location: loc("api/api.go", 50), Package: "api", Confidence: h},
			{Kind: inventory.KindMetric, Category: "prometheus", Name: "shop_orders_failed_total", Detail: "Orders that failed.", Location: loc("api/metrics.go", 8), Package: "api", Confidence: d, Attrs: map[string]string{"type": "counter", "labels": "reason"}},
			{Kind: inventory.KindMetric, Category: "prometheus", Name: "shop_orders_total", Detail: "Orders.", Location: loc("api/metrics.go", 14), Package: "api", Confidence: d, Attrs: map[string]string{"type": "counter"}},
			{Kind: inventory.KindTelemetry, Category: "logging", Name: "log/slog", Location: loc("cmd/shop/main.go", 4), Package: "cmd/shop", Confidence: d},
			{Kind: inventory.KindTelemetry, Category: "logging", Name: "log/slog", Location: loc("api/api.go", 4), Package: "api", Confidence: d},
		},
		Gaps: []inventory.Gap{
			{Rule: "no-readiness-endpoint", Severity: inventory.Low, Message: "There is a health route but no separate readiness route."},
			{Rule: "http-server-no-read-timeout", Severity: inventory.Medium, Message: "http.Server has no ReadTimeout or ReadHeaderTimeout.", Location: &inventory.Location{File: "cmd/shop/main.go", Line: 20}, Package: "cmd/shop"},
		},
	}
	inv.Sort()
	return inv
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/render -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden file; run go test ./internal/render -update and review the diff\n--- got ---\n%s", name, got)
	}
}

func TestMarkdownGolden(t *testing.T) {
	var b bytes.Buffer
	if err := Markdown(&b, sample(), Options{}); err != nil {
		t.Fatal(err)
	}
	golden(t, "operations.golden.md", b.Bytes())
}

func TestMermaidGolden(t *testing.T) {
	var b bytes.Buffer
	if err := Mermaid(&b, sample()); err != nil {
		t.Fatal(err)
	}
	golden(t, "diagram.golden.mmd", b.Bytes())
}

func TestJSONRoundTrip(t *testing.T) {
	var b bytes.Buffer
	in := sample()
	if err := JSON(&b, in); err != nil {
		t.Fatal(err)
	}
	var out inventory.Inventory
	if err := json.Unmarshal(b.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Facts) != len(in.Facts) || out.Gaps[0].Rule != "http-server-no-read-timeout" {
		t.Errorf("round trip lost data: %d facts, first gap %q", len(out.Facts), out.Gaps[0].Rule)
	}
	if strings.Contains(b.String(), `\u003c`) {
		t.Error("JSON should not HTML-escape")
	}
}

func TestCitations(t *testing.T) {
	inv := sample()
	var b bytes.Buffer
	_ = Markdown(&b, inv, Options{})
	if !strings.Contains(b.String(), "[store/db.go:5](https://github.com/acme/shop/blob/0123456789abcdef0123456789abcdef01234567/store/db.go#L5)") {
		t.Error("expected blob link built from repo URL and commit")
	}
	b.Reset()
	_ = Markdown(&b, inv, Options{LinkBase: "https://git.example.com/x/"})
	if !strings.Contains(b.String(), "[store/db.go:5](https://git.example.com/x/store/db.go#L5)") {
		t.Error("expected --link-base to win")
	}
	inv.RepoURL = ""
	b.Reset()
	_ = Markdown(&b, inv, Options{})
	if !strings.Contains(b.String(), "`store/db.go:5`") || strings.Contains(b.String(), "](http") {
		t.Error("expected plain citations without a repo URL")
	}
}

func TestRunbookOverride(t *testing.T) {
	var b bytes.Buffer
	_ = Markdown(&b, sample(), Options{Runbook: []Section{{Title: "Custom", Body: "hello"}}})
	if !strings.Contains(b.String(), "### Custom\n\nhello\n") || strings.Contains(b.String(), "### Is it up?") {
		t.Error("runbook override not used")
	}
}

func TestEmptyInventory(t *testing.T) {
	inv := &inventory.Inventory{Service: "empty", Root: "empty", Languages: map[string]int{}}
	var b bytes.Buffer
	if err := Markdown(&b, inv, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "No health or liveness route was found") {
		t.Error("empty runbook should say what is missing")
	}
}

func TestDiagramCap(t *testing.T) {
	inv := &inventory.Inventory{Service: "big"}
	for i := 0; i < maxDiagramPackages+5; i++ {
		inv.Facts = append(inv.Facts, inventory.Fact{Kind: inventory.KindDependency, Category: "redis", Name: "go-redis", Package: "pkg" + string(rune('a'+i%26)) + strings.Repeat("x", i/26)})
	}
	var b bytes.Buffer
	_ = Mermaid(&b, inv)
	if !strings.Contains(b.String(), "5 more packages") {
		t.Errorf("expected cap note:\n%s", b.String())
	}
}

func TestLabelEscaping(t *testing.T) {
	if got := label(`a "b" <c>`); got != "a #quot;b#quot; #lt;c#gt;" {
		t.Errorf("label = %q", got)
	}
	if got := cell("a|b\nc"); got != `a\|b c` {
		t.Errorf("cell = %q", got)
	}
}

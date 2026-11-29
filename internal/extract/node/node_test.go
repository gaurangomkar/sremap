package node

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

func extractFixture(t *testing.T, name string) extract.Result {
	t.Helper()
	p := filepath.Join("testdata", name)
	src, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Extract(context.Background(), extract.File{Path: name, AbsPath: p, Package: ".", Src: src})
	if err != nil {
		t.Fatalf("extract %s: %v", name, err)
	}
	return res
}

func names(res extract.Result, k inventory.Kind, cat string) map[string]inventory.Fact {
	out := map[string]inventory.Fact{}
	for _, f := range res.Facts {
		if f.Kind == k && f.Category == cat {
			out[f.Name] = f
		}
	}
	return out
}

func hasFact(res extract.Result, name string) bool {
	for _, f := range res.Facts {
		if f.Name == name {
			return true
		}
	}
	return false
}

func wantName(t *testing.T, facts map[string]inventory.Fact, name string) inventory.Fact {
	t.Helper()
	f, ok := facts[name]
	if !ok {
		t.Fatalf("%q not found in %v", name, facts)
	}
	return f
}

func TestMatch(t *testing.T) {
	e := New()
	for _, p := range []string{"app.ts", "src/app.ts", "app.js", "worker.tsx.js", "my-dist-app/src/app.ts"} {
		if !e.Match(p, false) {
			t.Errorf("Match(%q) = false", p)
		}
	}
	for _, p := range []string{
		"app.go", "types.d.ts", "dist/app.js", "apps/dist/client/app.js",
		"node_modules/pkg/app.js", "app.test.ts", "app.spec.js",
		"app_test.ts", "worker_test.js", "src/__tests__/app.ts",
	} {
		if e.Match(p, false) {
			t.Errorf("Match(%q) = true", p)
		}
	}
	if !e.Match("app.test.ts", true) || !e.Match("app_test.ts", true) || !e.Match("src/__tests__/app.ts", true) {
		t.Error("includeTests should match test files")
	}
	if e.Match("types.d.ts", true) {
		t.Error("includeTests should not match declaration files")
	}
}

func TestExtractApp(t *testing.T) {
	res := extractFixture(t, "app.ts")

	env := names(res, inventory.KindConfig, "env")
	for _, key := range []string{"KAFKA_BROKERS", "AWS_REGION", "PORT"} {
		wantName(t, env, key)
	}

	deps := names(res, inventory.KindDependency, "http")
	wantName(t, deps, "https://api.example.com/orders")
	for _, name := range []string{"PostgreSQL (pg)", "Redis (redis)", "Kafka (kafkajs)", "AWS SDK: s3", "pino"} {
		if !hasFact(res, name) {
			t.Errorf("dependency %q not found", name)
		}
	}

	resilience := names(res, inventory.KindResilience, "timeout")
	wantName(t, resilience, "2500")

	metrics := names(res, inventory.KindMetric, "prometheus")
	metric := wantName(t, metrics, "http_requests_total")
	if metric.Attrs["type"] != "counter" || metric.Attrs["labels"] != "method,route" {
		t.Errorf("metric attrs = %v", metric.Attrs)
	}
	if metric.Detail != "Total HTTP requests" {
		t.Errorf("metric help = %q", metric.Detail)
	}

	endpoints := names(res, inventory.KindEndpoint, "http")
	health := wantName(t, endpoints, "/healthz")
	if health.Attrs["method"] != "GET" || health.Attrs["role"] != "health" {
		t.Errorf("health attrs = %v", health.Attrs)
	}
	ready := wantName(t, endpoints, "/readyz")
	if ready.Attrs["role"] != "readiness" {
		t.Errorf("ready role = %q", ready.Attrs["role"])
	}
	orders := wantName(t, endpoints, "/api/orders")
	if orders.Attrs["method"] != "POST" || orders.Attrs["register"] != "app.post" {
		t.Errorf("orders attrs = %v", orders.Attrs)
	}

	for _, f := range res.Facts {
		if f.Confidence != inventory.Heuristic {
			t.Errorf("fact %q confidence = %q, want heuristic", f.Name, f.Confidence)
		}
		if f.Location.File != "app.ts" || f.Location.Line < 1 {
			t.Errorf("bad location on %q: %+v", f.Name, f.Location)
		}
		if f.Extractor != "node" {
			t.Errorf("extractor = %q", f.Extractor)
		}
	}
}

func TestExtractWorker(t *testing.T) {
	res := extractFixture(t, "worker.js")

	for _, key := range []string{"DB_HOST", "MONGO_URL"} {
		wantName(t, names(res, inventory.KindConfig, "env"), key)
	}

	deps := names(res, inventory.KindDependency, "http")
	wantName(t, deps, "https://REDACTED@api.example.com/v1")
	wantName(t, deps, "https://example.com/health")
	wantName(t, deps, "https://example.com/jobs")
	wantName(t, deps, "https://example.com/events")

	resilience := names(res, inventory.KindResilience, "timeout")
	wantName(t, resilience, "1500")
	wantName(t, resilience, "3000")

	for _, name := range []string{
		"MySQL (mysql2)", "Mongoose", "RabbitMQ (amqplib)",
		"winston", "bunyan",
	} {
		if !hasFact(res, name) {
			t.Errorf("fact %q not found", name)
		}
	}
}

func TestRedactURL(t *testing.T) {
	got := redactURL("https://user:secret@example.com/path")
	if !strings.Contains(got, "REDACTED") || strings.Contains(got, "secret") {
		t.Errorf("redactURL = %q", got)
	}
}

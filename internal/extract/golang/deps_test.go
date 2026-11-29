package golang

import (
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

func TestDependencies(t *testing.T) {
	res := extractFixture(t, "deps.go")

	mustFind(t, res, inventory.KindDependency, "http", "https://status.example.com/health")
	// constants in the same file are resolved
	mustFind(t, res, inventory.KindDependency, "http", "https://billing.internal.example.com/v1/charge")
	dyn := mustFind(t, res, inventory.KindDependency, "http", `{base + "/users"}`)
	if dyn.Attrs["dynamic"] != "true" {
		t.Errorf("expected dynamic attr, got %v", dyn.Attrs)
	}
	mustFind(t, res, inventory.KindDependency, "grpc", "inventory:9090")
	mustFind(t, res, inventory.KindDependency, "postgres", "postgres")
	mustFind(t, res, inventory.KindDependency, "redis", "cache:6379")
	mustFind(t, res, inventory.KindListener, "http", ":8080")
	mustFind(t, res, inventory.KindListener, "http", ":9090")

	for _, f := range res.Facts {
		if strings.Contains(f.Name, "hunter2") || strings.Contains(f.Detail, "hunter2") {
			t.Fatalf("DSN password leaked into fact: %+v", f)
		}
	}
}

func TestResilience(t *testing.T) {
	res := extractFixture(t, "deps.go")
	mustFind(t, res, inventory.KindResilience, "timeout", "5 * time.Second")
	mustFind(t, res, inventory.KindResilience, "timeout", "800 * time.Millisecond")
	mustFind(t, res, inventory.KindResilience, "timeout", "2 * time.Second")
	mustFind(t, res, inventory.KindResilience, "timeout", "3 * time.Second")
	mustFind(t, res, inventory.KindResilience, "retry", "3")
	mustFind(t, res, inventory.KindResilience, "circuit-breaker", "gobreaker")
	mustFind(t, res, inventory.KindResilience, "circuit-breaker", "open state timeout 30 * time.Second")
}

func TestGaps(t *testing.T) {
	res := extractFixture(t, "deps.go")
	want := map[string]int{
		"default-http-client":         2, // http.Get and http.DefaultClient
		"http-client-no-timeout":      1,
		"plaintext-grpc":              1,
		"sql-pool-defaults":           1,
		"http-server-no-read-timeout": 1,
		"listen-without-timeouts":     1,
	}
	for rule, n := range want {
		if got := len(gapsByRule(res, rule)); got != n {
			t.Errorf("rule %s: got %d gaps, want %d", rule, got, n)
		}
	}
	for _, g := range res.Gaps {
		if g.Location == nil || g.Location.Line == 0 {
			t.Errorf("gap without location: %+v", g)
		}
	}
}

func TestRedactURL(t *testing.T) {
	if got := extract.RedactURL("amqp://guest:guest@rabbit:5672/"); strings.Contains(got, "guest:guest") {
		t.Errorf("credentials not redacted: %s", got)
	}
	if got := extract.RedactURL("https://example.com/x"); got != "https://example.com/x" {
		t.Errorf("unexpected change: %s", got)
	}
}

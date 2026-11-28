package gaps

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

func fact(k inventory.Kind, cat, name string, attrs map[string]string) inventory.Fact {
	return inventory.Fact{Kind: k, Category: cat, Name: name, Attrs: attrs}
}

func rules(inv *inventory.Inventory) map[string]bool {
	Apply(inv)
	out := map[string]bool{}
	for _, g := range inv.Gaps {
		out[g.Rule] = true
	}
	return out
}

func TestBareService(t *testing.T) {
	inv := &inventory.Inventory{Facts: []inventory.Fact{
		fact(inventory.KindEntrypoint, "main", "cmd/app", nil),
		fact(inventory.KindListener, "http", ":8080", nil),
		fact(inventory.KindDependency, "postgres", "lib/pq", nil),
	}}
	got := rules(inv)
	for _, want := range []string{"no-health-endpoint", "no-metrics", "no-timeouts", "no-retry-or-breaker", "no-tracing", "no-logging-library"} {
		if !got[want] {
			t.Errorf("missing gap %s", want)
		}
	}
	if got["no-readiness-endpoint"] {
		t.Error("readiness gap only applies when a health route exists")
	}
}

func TestWellCoveredService(t *testing.T) {
	inv := &inventory.Inventory{Facts: []inventory.Fact{
		fact(inventory.KindEntrypoint, "main", "cmd/app", nil),
		fact(inventory.KindListener, "http", ":8080", nil),
		fact(inventory.KindEndpoint, "http", "/healthz", map[string]string{"role": "health"}),
		fact(inventory.KindEndpoint, "http", "/readyz", map[string]string{"role": "readiness"}),
		fact(inventory.KindMetric, "prometheus", "app_requests_total", nil),
		fact(inventory.KindDependency, "postgres", "lib/pq", nil),
		{Kind: inventory.KindResilience, Category: "timeout", Name: "5s", Detail: "http.Client.Timeout"},
		fact(inventory.KindResilience, "retry", "backoff.Retry", nil),
		fact(inventory.KindTelemetry, "tracing", "OpenTelemetry", nil),
		fact(inventory.KindTelemetry, "logging", "log/slog", nil),
	}}
	if got := rules(inv); len(got) != 0 {
		t.Errorf("expected no gaps, got %v", got)
	}
}

func TestReadiness(t *testing.T) {
	inv := &inventory.Inventory{Facts: []inventory.Fact{
		fact(inventory.KindEndpoint, "http", "/-/healthy", map[string]string{"role": "liveness"}),
	}}
	got := rules(inv)
	if !got["no-readiness-endpoint"] || got["no-health-endpoint"] {
		t.Errorf("got %v", got)
	}
}

func TestLibraryWithNoServer(t *testing.T) {
	// A plain library with no listener, endpoints or deps should be quiet.
	inv := &inventory.Inventory{}
	if got := rules(inv); len(got) != 0 {
		t.Errorf("expected no gaps, got %v", got)
	}
}

func TestServerTimeoutIsNotOutbound(t *testing.T) {
	inv := &inventory.Inventory{Facts: []inventory.Fact{
		fact(inventory.KindDependency, "postgres", "lib/pq", nil),
		{Kind: inventory.KindResilience, Category: "timeout", Name: "5s", Detail: "http.Server.ReadTimeout"},
	}}
	if !rules(inv)["no-timeouts"] {
		t.Error("a server timeout should not satisfy no-timeouts")
	}
}

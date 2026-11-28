package golang

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

func TestMetrics(t *testing.T) {
	res := extractFixture(t, "observe.go")

	req := mustFind(t, res, inventory.KindMetric, "prometheus", "shop_http_requests_total")
	if req.Attrs["type"] != "counter" || req.Attrs["labels"] != "code,method" || req.Detail != "Number of HTTP requests." {
		t.Errorf("requests metric: %+v", req)
	}
	lat := mustFind(t, res, inventory.KindMetric, "prometheus", "request_duration_seconds")
	if lat.Attrs["type"] != "histogram" || lat.Attrs["buckets"] != "prometheus.DefBuckets" {
		t.Errorf("latency metric: %+v", lat.Attrs)
	}
	q := mustFind(t, res, inventory.KindMetric, "prometheus", "shop_queue_depth")
	if q.Attrs["labels"] != "queue" {
		t.Errorf("desc labels: %+v", q.Attrs)
	}
	mustFind(t, res, inventory.KindMetric, "expvar", "cache_hits")
	prom := 0
	for _, f := range res.Facts {
		if f.Kind == inventory.KindMetric && f.Category == "prometheus" {
			prom++
		}
	}
	if prom != 3 {
		t.Errorf("got %d prometheus metrics, want 3 (empty Opts are skipped)", prom)
	}
	o := mustFind(t, res, inventory.KindMetric, "otel", "orders.created")
	if o.Detail != "Orders created." || o.Attrs["unit"] != "1" {
		t.Errorf("otel metric: %+v", o)
	}
	mustFind(t, res, inventory.KindTelemetry, "tracer", "shop/orders")
}

func TestRoutes(t *testing.T) {
	res := extractFixture(t, "observe.go")

	cases := map[string]string{
		"/metrics":       "metrics",
		"/healthz":       "health",
		"/readyz":        "readiness",
		"/api/v1/orders": "api",
		"/-/reload":      "reload",
	}
	for path, role := range cases {
		f := mustFind(t, res, inventory.KindEndpoint, "http", path)
		if f.Attrs["role"] != role {
			t.Errorf("%s: role %q, want %q", path, f.Attrs["role"], role)
		}
	}
	if m := mustFind(t, res, inventory.KindEndpoint, "http", "/readyz").Attrs["method"]; m != "GET" {
		t.Errorf("Go 1.22 pattern method = %q", m)
	}
	if m := mustFind(t, res, inventory.KindEndpoint, "http", "/api/v1/orders").Attrs["method"]; m != "POST" {
		t.Errorf("gorilla Methods = %q", m)
	}
	if len(find(res, inventory.KindEndpoint, "http", "http://example.com/not-a-route")) != 0 {
		t.Error("http.Get must not be a route")
	}
	mustFind(t, res, inventory.KindEndpoint, "metrics", "promhttp.Handler")
	mustFind(t, res, inventory.KindEndpoint, "grpc", "grpc.health.v1.Health")
	mustFind(t, res, inventory.KindEndpoint, "grpc", "Orders")
}

func TestRouteRole(t *testing.T) {
	for in, want := range map[string]string{
		"/-/healthy": "liveness", "/-/ready": "readiness", "/livez": "liveness",
		"/debug/pprof/": "debug", "/api/v2/alerts": "api", "/status": "api", "/ping": "health",
	} {
		if got := routeRole(in); got != want {
			t.Errorf("routeRole(%q) = %q, want %q", in, got, want)
		}
	}
}

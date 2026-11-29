package extract

import (
	"strings"
	"testing"
)

func TestRouteRole(t *testing.T) {
	for in, want := range map[string]string{
		"/-/healthy": "liveness", "/-/ready": "readiness", "/livez": "liveness",
		"/debug/pprof/": "debug", "/api/v2/alerts": "api", "/status": "api", "/ping": "health",
		"/actuator/health": "health", "/actuator/health/readiness": "readiness",
		"/actuator/health/liveness": "liveness", "/actuator/prometheus": "metrics",
		"/up": "health", "/health/live": "liveness", "/healthz": "health", "/metrics": "metrics",
	} {
		if got := RouteRole(in); got != want {
			t.Errorf("RouteRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactURL(t *testing.T) {
	if got := RedactURL("amqp://guest:guest@rabbit:5672/"); strings.Contains(got, "guest:guest") {
		t.Errorf("credentials leaked: %s", got)
	}
	for _, s := range []string{"https://example.com/x", "not a url", "host:9092"} {
		if got := RedactURL(s); got != s {
			t.Errorf("RedactURL(%q) = %q", s, got)
		}
	}
}

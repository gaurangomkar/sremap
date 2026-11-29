// Package gaps works out repo-wide gaps from the combined facts of a scan.
//
// File-level gaps (an http.Client with no timeout, say) come from the
// extractors. The rules here look at the whole inventory, for things like
// "this service listens on a port but has no health endpoint".
package gaps

import (
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Rule looks at an inventory and returns any gaps it finds.
type Rule struct {
	ID       string
	Severity inventory.Severity
	Check    func(inv *inventory.Inventory) (string, bool)
}

// Rules is the list of repo-wide rules, in report order.
var Rules = []Rule{
	{"no-health-endpoint", inventory.High, noHealth},
	{"no-readiness-endpoint", inventory.Low, noReadiness},
	{"no-metrics", inventory.Medium, noMetrics},
	{"no-timeouts", inventory.Medium, noTimeouts},
	{"no-retry-or-breaker", inventory.Low, noRetry},
	{"no-tracing", inventory.Info, noTracing},
	{"no-logging-library", inventory.Info, noLogging},
}

// Apply runs every rule and appends the gaps to inv.
func Apply(inv *inventory.Inventory) {
	for _, r := range Rules {
		if msg, bad := r.Check(inv); bad {
			inv.Gaps = append(inv.Gaps, inventory.Gap{Rule: r.ID, Severity: r.Severity, Message: msg})
		}
	}
}

func serves(inv *inventory.Inventory) bool {
	return inv.Count(inventory.KindListener) > 0 || inv.Count(inventory.KindEndpoint) > 0
}

func hasRole(inv *inventory.Inventory, roles ...string) bool {
	for _, f := range inv.ByKind(inventory.KindEndpoint) {
		for _, r := range roles {
			if f.Attrs["role"] == r {
				return true
			}
		}
	}
	return false
}

func hasCategory(inv *inventory.Inventory, k inventory.Kind, cats ...string) bool {
	for _, f := range inv.ByKind(k) {
		for _, c := range cats {
			if f.Category == c {
				return true
			}
		}
	}
	return false
}

func noHealth(inv *inventory.Inventory) (string, bool) {
	if !serves(inv) || hasRole(inv, "health", "liveness", "readiness") {
		return "", false
	}
	return "The service serves traffic but no health or liveness route was found. Load balancers and Kubernetes probes have nothing to check.", true
}

func noReadiness(inv *inventory.Inventory) (string, bool) {
	if !serves(inv) || !hasRole(inv, "health", "liveness") || hasRole(inv, "readiness") {
		return "", false
	}
	return "There is a health route but no separate readiness route. Traffic may reach the service before it is ready.", true
}

func noMetrics(inv *inventory.Inventory) (string, bool) {
	if !serves(inv) || inv.Count(inventory.KindMetric) > 0 || hasRole(inv, "metrics") {
		return "", false
	}
	return "No metric registrations or metrics endpoint were found.", true
}

func noTimeouts(inv *inventory.Inventory) (string, bool) {
	if inv.Count(inventory.KindDependency) == 0 {
		return "", false
	}
	for _, f := range inv.ByKind(inventory.KindResilience) {
		// Server-side timeouts protect the service from slow clients, not
		// from slow dependencies, so they do not count here.
		if f.Category == "timeout" && !strings.HasPrefix(f.Detail, "http.Server.") {
			return "", false
		}
	}
	return "Outbound dependencies were found but no client-side timeouts were set anywhere. A slow dependency can hang requests.", true
}

func noRetry(inv *inventory.Inventory) (string, bool) {
	if inv.Count(inventory.KindDependency) == 0 || hasCategory(inv, inventory.KindResilience, "retry", "circuit-breaker") {
		return "", false
	}
	return "No retry or circuit breaker code was found. That can be fine, but check how the service behaves when a dependency fails.", true
}

func noTracing(inv *inventory.Inventory) (string, bool) {
	if inv.Count(inventory.KindDependency) == 0 || hasCategory(inv, inventory.KindTelemetry, "tracing", "tracer") {
		return "", false
	}
	return "No tracing library was found. Following a request across services will rely on logs.", true
}

func noLogging(inv *inventory.Inventory) (string, bool) {
	if inv.Count(inventory.KindEntrypoint) == 0 || hasCategory(inv, inventory.KindTelemetry, "logging") {
		return "", false
	}
	return "No logging library was found. sremap recognises the common ones for each language (slog, zap, structlog, winston, pino, SLF4J, Serilog, Monolog and others), so this service may be writing to stdout by hand.", true
}

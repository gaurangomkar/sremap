package golang

import (
	"go/ast"
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// routeMethods are method names that register an HTTP handler on common
// routers: net/http ServeMux, chi, gorilla/mux, gin, echo and
// prometheus/common/route.
var routeMethods = map[string]string{
	"Handle": "", "HandleFunc": "", "Path": "", "PathPrefix": "", "Any": "",
	"Get": "GET", "Post": "POST", "Put": "PUT", "Delete": "DELETE", "Del": "DELETE",
	"Patch": "PATCH", "Head": "HEAD", "Options": "OPTIONS",
	"GET": "GET", "POST": "POST", "PUT": "PUT", "DELETE": "DELETE", "PATCH": "PATCH",
	"HEAD": "HEAD", "OPTIONS": "OPTIONS",
}

var methodPrefix = regexp.MustCompile(`^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS) +`)

// role patterns, checked in order against the route path.
var roles = []struct {
	role string
	re   *regexp.Regexp
}{
	{"readiness", regexp.MustCompile(`(?i)(readyz|readiness|/-/ready|/ready\b)`)},
	{"liveness", regexp.MustCompile(`(?i)(livez|liveness|/alive\b|/-/healthy)`)},
	{"health", regexp.MustCompile(`(?i)(healthz|/health\b|/healthcheck|/ping\b|/status\b)`)},
	{"metrics", regexp.MustCompile(`(?i)/metrics\b`)},
	{"debug", regexp.MustCompile(`(?i)/debug/`)},
	{"reload", regexp.MustCompile(`(?i)/-/reload\b`)},
}

func routeRole(p string) string {
	for _, r := range roles {
		if r.re.MatchString(p) {
			return r.role
		}
	}
	return "api"
}

func (fc *fileCtx) routeCall(c *ast.CallExpr, stack []ast.Node) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || len(c.Args) == 0 {
		return
	}
	m := sel.Sel.Name
	verb, ok := routeMethods[m]
	if !ok {
		return
	}
	p, _, isPkg := fc.pkgRef(c.Fun)
	conf := inventory.Heuristic
	if isPkg {
		// Only http.Handle and http.HandleFunc are routes at package level.
		// http.Get and friends are client calls.
		if p != "net/http" || (m != "Handle" && m != "HandleFunc") {
			return
		}
		conf = inventory.Declared
	}
	// Route registration needs a handler argument (gorilla's Path/PathPrefix
	// are the exception and take only the path).
	if len(c.Args) < 2 && m != "Path" && m != "PathPrefix" {
		return
	}
	route := fc.concatText(c.Args[0])
	if !strings.Contains(route, "/") || strings.Contains(route, "://") {
		return
	}
	if !strings.HasPrefix(route, "/") && !strings.HasPrefix(route, "{") && !methodPrefix.MatchString(route) {
		return
	}
	if mp := methodPrefix.FindStringSubmatch(route); mp != nil {
		verb = mp[1]
		route = strings.TrimSpace(route[len(mp[0]):])
	}
	// gorilla/mux: r.HandleFunc("/x", h).Methods("GET")
	for _, outer := range chain(c, stack) {
		if methodName(outer) == "Methods" {
			var vs []string
			for _, a := range outer.Args {
				vs = append(vs, fc.valueOrText(a))
			}
			verb = strings.Join(vs, ",")
		}
	}
	attrs := map[string]string{"role": routeRole(route), "register": m}
	if verb != "" {
		attrs["method"] = verb
	}
	detail := strings.TrimSpace(verb + " " + route)
	fc.add(inventory.KindEndpoint, "http", route, detail, c, conf, attrs)
}

// telemetryCall records tracer and gRPC service names.
func (fc *fileCtx) telemetryCall(c *ast.CallExpr) {
	var m string
	switch f := c.Fun.(type) {
	case *ast.SelectorExpr:
		m = f.Sel.Name
	case *ast.Ident:
		m = f.Name
	default:
		return
	}
	if m == "Tracer" && len(c.Args) >= 1 && fc.hasImportPrefix("go.opentelemetry.io/otel") {
		if name, ok := fc.strValue(c.Args[0]); ok {
			fc.add(inventory.KindTelemetry, "tracer", name, "OpenTelemetry tracer", c, inventory.Declared, nil)
		}
		return
	}
	// pb.RegisterFooServer(grpcServer, impl)
	if strings.HasPrefix(m, "Register") && strings.HasSuffix(m, "Server") && len(m) > len("RegisterServer") && len(c.Args) == 2 {
		svc := strings.TrimSuffix(strings.TrimPrefix(m, "Register"), "Server")
		fc.add(inventory.KindEndpoint, "grpc", svc, m, c, inventory.Heuristic, map[string]string{"role": "api"})
		return
	}
	if p, fn, ok := fc.pkgRef(c.Fun); ok && p == "google.golang.org/grpc/health" && fn == "NewServer" {
		fc.add(inventory.KindEndpoint, "grpc", "grpc.health.v1.Health", "grpc health service", c, inventory.Declared, map[string]string{"role": "health"})
	}
}

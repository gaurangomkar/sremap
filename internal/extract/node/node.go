// Package node finds operational facts in JavaScript and TypeScript source.
//
// It is a regex-based first pass: names are not resolved to imports or types,
// so every fact is marked heuristic and may be a false positive.
package node

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Extractor implements extract.Extractor for Node source files.
type Extractor struct{}

// New returns the Node extractor.
func New() *Extractor { return &Extractor{} }

func (*Extractor) Name() string     { return "node" }
func (*Extractor) Language() string { return "Node.js" }

func (*Extractor) Match(p string, includeTests bool) bool {
	p = strings.ToLower(p)
	if !strings.HasSuffix(p, ".ts") && !strings.HasSuffix(p, ".js") {
		return false
	}
	if strings.HasSuffix(p, ".d.ts") {
		return false
	}
	for _, dir := range strings.Split(path.Dir(p), "/") {
		if dir == "node_modules" || dir == "dist" {
			return false
		}
	}
	if !includeTests {
		base := strings.TrimSuffix(path.Base(p), path.Ext(p))
		if strings.Contains(p, "/__tests__/") || strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".spec") || strings.HasSuffix(base, "_test") {
			return false
		}
	}
	return true
}

var (
	envDot       = regexp.MustCompile(`process\.env\.([A-Za-z_$][\w$]*)`)
	envBracket   = regexp.MustCompile(`process\.env\[\s*["']([^"']+)["']\s*\]`)
	fetchCall    = regexp.MustCompile(`\bfetch\(\s*["'\x60]([^"'\x60]+)["'\x60]`)
	axiosCall    = regexp.MustCompile(`\baxios\.(?:get|post|put|patch|delete|head)\(\s*["'\x60]([^"'\x60]+)["'\x60]`)
	gotCall      = regexp.MustCompile(`\bgot(?:\.\w+)?\(\s*["'\x60]([^"'\x60]+)["'\x60]`)
	baseURL      = regexp.MustCompile(`\bbaseURL:\s*["'\x60]([^"'\x60]+)["'\x60]`)
	timeoutOpt   = regexp.MustCompile(`\btimeout:\s*([^,}\n]+)`)
	abortTimeout = regexp.MustCompile(`AbortSignal\.timeout\(\s*([^)]+)\)`)
	importSpec   = regexp.MustCompile(`\b(?:from|require|import)\s*\(?\s*["']([^"']+)["']`)
	counterNew   = regexp.MustCompile(`new\s+Counter\s*\(\s*\{`)
	metricName   = regexp.MustCompile(`\bname:\s*["']([^"']+)["']`)
	metricHelp   = regexp.MustCompile(`\bhelp:\s*["']([^"']+)["']`)
	metricLabels = regexp.MustCompile(`\blabelNames:\s*\[([^\]]*)\]`)
	routeCall    = regexp.MustCompile(`\b(app|router|fastify|server)\.(get|post|put|delete|patch|head|options)\(\s*["']([^"']+)["']`)
	nestRoute    = regexp.MustCompile(`@(Get|Post|Put|Delete|Patch)\(\s*["']?([^"')]*)["']?\s*\)`)
)

type depLib struct {
	category string
	name     string
}

var depLibs = map[string]depLib{
	"pg":       {"postgres", "PostgreSQL (pg)"},
	"mysql2":   {"mysql", "MySQL (mysql2)"},
	"ioredis":  {"redis", "Redis (ioredis)"},
	"redis":    {"redis", "Redis (redis)"},
	"mongodb":  {"mongodb", "MongoDB"},
	"mongoose": {"mongodb", "Mongoose"},
	"kafkajs":  {"kafka", "Kafka (kafkajs)"},
	"amqplib":  {"amqp", "RabbitMQ (amqplib)"},
}

var logLibs = map[string]string{
	"pino": "pino", "winston": "winston", "bunyan": "bunyan",
}

// lookupDepLib matches package subpaths such as mysql2/promise. The longest
// matching prefix wins.
func lookupDepLib(pkg string) (depLib, bool) {
	var best depLib
	longest := ""
	for prefix, lib := range depLibs {
		if (pkg == prefix || strings.HasPrefix(pkg, prefix+"/")) && len(prefix) > len(longest) {
			best, longest = lib, prefix
		}
	}
	return best, longest != ""
}

type fileResult struct {
	file  extract.File
	facts []inventory.Fact
}

func (r *fileResult) add(k inventory.Kind, cat, name, detail string, line int, attrs map[string]string) {
	r.facts = append(r.facts, inventory.Fact{
		Kind:       k,
		Category:   cat,
		Name:       name,
		Detail:     detail,
		Attrs:      attrs,
		Location:   inventory.Location{File: r.file.Path, Line: line},
		Package:    r.file.Package,
		Confidence: inventory.Heuristic,
		Extractor:  "node",
	})
}

// Extract reads one TypeScript or JavaScript file line by line.
func (*Extractor) Extract(_ context.Context, f extract.File) (extract.Result, error) {
	r := &fileResult{file: f}
	lines := strings.Split(string(f.Src), "\n")
	for i, line := range lines {
		r.envVars(i+1, line)
		r.httpCalls(i+1, line)
		r.timeoutOptions(i+1, line)
		r.imports(i+1, line)
		r.counter(lines, i)
		r.routes(i+1, line)
	}
	return extract.Result{Facts: r.facts}, nil
}

func (r *fileResult) envVars(line int, src string) {
	for _, m := range envDot.FindAllStringSubmatch(src, -1) {
		r.add(inventory.KindConfig, "env", m[1], "process.env", line, nil)
	}
	for _, m := range envBracket.FindAllStringSubmatch(src, -1) {
		r.add(inventory.KindConfig, "env", m[1], "process.env", line, nil)
	}
}

func (r *fileResult) httpCalls(line int, src string) {
	calls := []struct {
		re     *regexp.Regexp
		detail string
	}{
		{fetchCall, "fetch"},
		{axiosCall, "axios request"},
		{gotCall, "got"},
	}
	for _, c := range calls {
		for _, m := range c.re.FindAllStringSubmatch(src, -1) {
			r.add(inventory.KindDependency, "http", redactURL(m[1]), c.detail, line, map[string]string{"call": c.detail})
		}
	}
	for _, m := range baseURL.FindAllStringSubmatch(src, -1) {
		r.add(inventory.KindDependency, "http", redactURL(m[1]), "axios baseURL", line, nil)
	}
}

func (r *fileResult) timeoutOptions(line int, src string) {
	for _, m := range timeoutOpt.FindAllStringSubmatch(src, -1) {
		r.add(inventory.KindResilience, "timeout", strings.TrimSpace(m[1]), "timeout option", line, nil)
	}
	for _, m := range abortTimeout.FindAllStringSubmatch(src, -1) {
		r.add(inventory.KindResilience, "timeout", strings.TrimSpace(m[1]), "AbortSignal.timeout", line, nil)
	}
}

func (r *fileResult) imports(line int, src string) {
	for _, m := range importSpec.FindAllStringSubmatch(src, -1) {
		pkg := m[1]
		attrs := map[string]string{"source": "import"}
		if lib, ok := lookupDepLib(pkg); ok {
			r.add(inventory.KindDependency, lib.category, lib.name, pkg, line, attrs)
		}
		if strings.HasPrefix(pkg, "@aws-sdk/client-") {
			service := strings.TrimPrefix(pkg, "@aws-sdk/client-")
			r.add(inventory.KindDependency, "aws", "AWS SDK: "+service, pkg, line, attrs)
		}
		if name, ok := logLibs[pkg]; ok {
			r.add(inventory.KindTelemetry, "logging", name, pkg, line, attrs)
		}
	}
}

func (r *fileResult) counter(lines []string, i int) {
	if !counterNew.MatchString(lines[i]) {
		return
	}
	block := lines[i]
	for j := i + 1; j < len(lines) && j < i+8; j++ {
		block += "\n" + lines[j]
		if strings.Contains(lines[j], "})") {
			break
		}
	}
	name := firstSubmatch(metricName, block)
	if name == "" {
		return
	}
	attrs := map[string]string{"type": "counter"}
	if labels := firstSubmatch(metricLabels, block); labels != "" {
		attrs["labels"] = cleanLabels(labels)
	}
	r.add(inventory.KindMetric, "prometheus", name, firstSubmatch(metricHelp, block), i+1, attrs)
}

func (r *fileResult) routes(line int, src string) {
	for _, m := range routeCall.FindAllStringSubmatch(src, -1) {
		route := m[3]
		if !strings.HasPrefix(route, "/") || strings.Contains(route, "://") {
			continue
		}
		r.endpoint(line, strings.ToUpper(m[2]), route, m[1]+"."+m[2])
	}
	for _, m := range nestRoute.FindAllStringSubmatch(src, -1) {
		route := m[2]
		if route == "" {
			route = "/"
		} else if !strings.HasPrefix(route, "/") {
			route = "/" + route
		}
		r.endpoint(line, strings.ToUpper(m[1]), route, "@"+m[1])
	}
}

func (r *fileResult) endpoint(line int, method, route, register string) {
	attrs := map[string]string{
		"method":   method,
		"role":     routeRole(route),
		"register": register,
	}
	r.add(inventory.KindEndpoint, "http", route, method+" "+route, line, attrs)
}

func routeRole(route string) string {
	lower := strings.ToLower(route)
	switch {
	case strings.Contains(lower, "ready"):
		return "readiness"
	case strings.Contains(lower, "live"):
		return "liveness"
	case strings.Contains(lower, "health"), strings.Contains(lower, "/ping"):
		return "health"
	case strings.Contains(lower, "metrics"):
		return "metrics"
	}
	return "api"
}

func firstSubmatch(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func cleanLabels(s string) string {
	var out []string
	for _, label := range strings.Split(s, ",") {
		label = strings.Trim(strings.TrimSpace(label), `"'`)
		if label != "" {
			out = append(out, label)
		}
	}
	return strings.Join(out, ",")
}

// redactURL hides credentials in a URL literal.
func redactURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	u.User = url.User("REDACTED")
	return u.String()
}

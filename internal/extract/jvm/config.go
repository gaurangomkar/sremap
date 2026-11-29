package jvm

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Config reads Spring Boot application.properties and application.yml, and
// checks Maven and Gradle builds for Spring Boot Actuator.
type Config struct{}

// NewConfig returns the JVM config extractor. Register it before Kotlin so
// build.gradle.kts files come here.
func NewConfig() *Config { return &Config{} }

func (*Config) Name() string     { return "jvm-config" }
func (*Config) Language() string { return "JVM config" }

var springFileRe = regexp.MustCompile(`^(application|bootstrap)(-[\w.-]+)?\.(properties|ya?ml)$`)

func (*Config) Match(p string, includeTests bool) bool {
	if !includeTests && isTest(p) {
		return false
	}
	if strings.Contains(p, "/build/") || strings.HasPrefix(p, "build/") || strings.Contains(p, "/target/") {
		return false
	}
	base := path.Base(p)
	switch base {
	case "pom.xml", "build.gradle", "build.gradle.kts":
		return true
	}
	return springFileRe.MatchString(base)
}

type entry struct {
	key, val string
	line     int
}

func (c *Config) Extract(_ context.Context, f extract.File) (extract.Result, error) {
	base := path.Base(f.Path)
	r := &cfgResult{file: f}
	switch {
	case base == "pom.xml" || strings.HasPrefix(base, "build.gradle"):
		r.manifest()
		return r.res, nil
	case strings.HasSuffix(base, ".properties"):
		r.apply(parseProperties(f.Src))
	default:
		es, err := parseYAML(f.Src)
		r.apply(es)
		if err != nil {
			return r.res, err
		}
	}
	return r.res, nil
}

func parseProperties(src []byte) []entry {
	var out []entry
	sc := bufio.NewScanner(bytes.NewReader(src))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s == "" || s[0] == '#' || s[0] == '!' {
			continue
		}
		i := strings.IndexAny(s, "=:")
		if i <= 0 {
			continue
		}
		out = append(out, entry{key: strings.TrimSpace(s[:i]), val: strings.TrimSpace(s[i+1:]), line: line})
	}
	return out
}

func parseYAML(src []byte) ([]entry, error) {
	var out []entry
	dec := yaml.NewDecoder(bytes.NewReader(src))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, fmt.Errorf("yaml: %w", err)
		}
		flatten(&doc, "", &out)
	}
}

func flatten(n *yaml.Node, prefix string, out *[]entry) {
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			flatten(c, prefix, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if prefix != "" {
				k = prefix + "." + k
			}
			v := n.Content[i+1]
			if v.Kind == yaml.ScalarNode {
				*out = append(*out, entry{key: k, val: v.Value, line: n.Content[i].Line})
				continue
			}
			flatten(v, k, out)
		}
	case yaml.SequenceNode:
		var vals []string
		scalar := true
		for i, c := range n.Content {
			if c.Kind == yaml.ScalarNode {
				vals = append(vals, c.Value)
				continue
			}
			scalar = false
			flatten(c, prefix+"["+strconv.Itoa(i)+"]", out)
		}
		if scalar && len(vals) > 0 {
			*out = append(*out, entry{key: prefix, val: strings.Join(vals, ","), line: n.Line})
		}
	}
}

type cfgResult struct {
	file extract.File
	res  extract.Result
	seen map[string]bool
}

func (r *cfgResult) fact(k inventory.Kind, cat, name, detail string, line int, conf inventory.Confidence, attrs map[string]string) {
	key := fmt.Sprintf("%s|%s|%s|%d", k, cat, name, line)
	if r.seen == nil {
		r.seen = map[string]bool{}
	}
	if r.seen[key] {
		return
	}
	r.seen[key] = true
	if len(attrs) == 0 {
		attrs = nil
	}
	r.res.Facts = append(r.res.Facts, inventory.Fact{
		Kind: k, Category: cat, Name: name, Detail: detail, Attrs: attrs,
		Location: inventory.Location{File: r.file.Path, Line: line},
		Package:  r.file.Package, Confidence: conf, Extractor: "jvm-config",
	})
}

var envNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// resolve replaces ${X:default} with the default, or {X} when there is
// none, so a value can be shown. dynamic is true when anything was left.
func resolve(v string) (string, bool) {
	dyn := false
	out := placeholderRe.ReplaceAllStringFunc(v, func(m string) string {
		p := placeholderRe.FindStringSubmatch(m)
		if p[2] != "" {
			return p[2]
		}
		dyn = true
		return "{" + p[1] + "}"
	})
	return out, dyn
}

var dashes = strings.NewReplacer("-", "", "_", "")

func normKey(k string) string {
	return strings.ToLower(dashes.Replace(k))
}

var instanceRe = regexp.MustCompile(`^resilience4j\.(retry|circuitbreaker|ratelimiter|timelimiter|bulkhead)\.(?:instances|configs)\.([^.]+)\.`)

func (r *cfgResult) apply(es []entry) {
	h, d := inventory.Heuristic, inventory.Declared
	for _, e := range es {
		// env vars referenced from config
		for _, m := range placeholderRe.FindAllStringSubmatch(e.val, -1) {
			if envNameRe.MatchString(m[1]) {
				attrs := map[string]string{"key": e.key}
				if m[2] != "" {
					attrs["default"] = extract.RedactURL(m[2])
				}
				r.fact(inventory.KindConfig, "env", m[1], "referenced from "+e.key, e.line, d, attrs)
			}
		}
		val, dyn := resolve(e.val)
		show := extract.RedactURL(val)
		dynAttr := map[string]string{"key": e.key}
		if dyn {
			dynAttr["dynamic"] = "true"
		}
		nk := normKey(e.key)
		switch nk {
		case "server.port":
			r.fact(inventory.KindListener, "http", show, e.key, e.line, d, dynAttr)
			continue
		case "management.server.port":
			r.fact(inventory.KindListener, "http", show, e.key+" (actuator)", e.line, d, dynAttr)
			continue
		case "grpc.server.port", "spring.grpc.server.port":
			r.fact(inventory.KindListener, "grpc", show, e.key, e.line, d, dynAttr)
			continue
		case "spring.datasource.url", "spring.r2dbc.url", "spring.datasource.hikari.jdbcurl", "spring.flyway.url", "spring.liquibase.url":
			u := strings.Replace(val, "r2dbc:", "jdbc:", 1)
			cat, target := JDBCTarget(u)
			r.fact(inventory.KindDependency, cat, target, e.key, e.line, d, dynAttr)
			continue
		case "spring.kafka.bootstrapservers", "spring.cloud.stream.kafka.binder.brokers", "kafka.bootstrapservers":
			r.fact(inventory.KindDependency, "kafka", show, e.key, e.line, d, dynAttr)
			continue
		case "spring.data.redis.host", "spring.redis.host", "spring.data.redis.url", "spring.redis.url":
			r.fact(inventory.KindDependency, "redis", show, e.key, e.line, d, dynAttr)
			continue
		case "spring.rabbitmq.host", "spring.rabbitmq.addresses":
			r.fact(inventory.KindDependency, "amqp", show, e.key, e.line, d, dynAttr)
			continue
		case "spring.data.mongodb.host":
			r.fact(inventory.KindDependency, "mongodb", show, e.key, e.line, d, dynAttr)
			continue
		case "spring.data.mongodb.uri":
			r.fact(inventory.KindDependency, "mongodb", "MongoDB", e.key, e.line, d, nil)
			continue
		case "spring.elasticsearch.uris":
			r.fact(inventory.KindDependency, "elasticsearch", show, e.key, e.line, d, dynAttr)
			continue
		case "management.endpoints.web.exposure.include":
			if strings.TrimSpace(val) == "*" || strings.Contains(val, "heapdump") || strings.Contains(val, "env") {
				r.res.Gaps = append(r.res.Gaps, inventory.Gap{
					Rule: "actuator-exposes-sensitive", Severity: inventory.Medium,
					Message:  "Actuator exposes " + strings.TrimSpace(val) + ". heapdump and env can leak secrets; expose health, info and prometheus only, or put the management port behind auth.",
					Location: &inventory.Location{File: r.file.Path, Line: e.line}, Package: r.file.Package,
				})
			}
			continue
		case "management.endpoint.health.probes.enabled":
			if val == "true" {
				r.fact(inventory.KindEndpoint, "http", "/actuator/health/liveness", "GET /actuator/health/liveness", e.line, d, map[string]string{"method": "GET", "role": "liveness", "register": e.key})
				r.fact(inventory.KindEndpoint, "http", "/actuator/health/readiness", "GET /actuator/health/readiness", e.line, d, map[string]string{"method": "GET", "role": "readiness", "register": e.key})
			}
			continue
		}
		if m := instanceRe.FindStringSubmatch(e.key); m != nil {
			cat := map[string]string{"retry": "retry", "circuitbreaker": "circuit-breaker", "ratelimiter": "rate-limit", "timelimiter": "timeout", "bulkhead": "circuit-breaker"}[m[1]]
			r.fact(inventory.KindResilience, cat, m[2]+" "+e.key[len(m[0]):]+"="+show, e.key, e.line, d, map[string]string{"instance": m[2]})
			continue
		}
		last := nk[strings.LastIndex(nk, ".")+1:]
		switch {
		case strings.Contains(last, "timeout") && val != "" && val != "-1" && val != "0":
			r.fact(inventory.KindResilience, "timeout", show, e.key, e.line, h, dynAttr)
		case last == "maxattempts" || last == "maxretries" || last == "retries" || last == "retryattempts":
			r.fact(inventory.KindResilience, "retry", show, e.key, e.line, h, dynAttr)
		case (strings.HasSuffix(last, "url") || strings.HasSuffix(last, "uri") || last == "endpoint" || last == "host") &&
			(strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://")):
			r.fact(inventory.KindDependency, "http", show, e.key, e.line, h, dynAttr)
		}
	}
}

// manifest looks for Spring Boot Actuator and the Prometheus registry in
// a Maven or Gradle build.
func (r *cfgResult) manifest() {
	sc := bufio.NewScanner(bytes.NewReader(r.file.Src))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		s := sc.Text()
		switch {
		case strings.Contains(s, "spring-boot-starter-actuator"):
			r.fact(inventory.KindEndpoint, "http", "/actuator/health", "GET /actuator/health", line, inventory.Declared,
				map[string]string{"method": "GET", "role": "health", "register": "spring-boot-starter-actuator"})
		case strings.Contains(s, "micrometer-registry-prometheus"):
			r.fact(inventory.KindEndpoint, "http", "/actuator/prometheus", "GET /actuator/prometheus", line, inventory.Declared,
				map[string]string{"method": "GET", "role": "metrics", "register": "micrometer-registry-prometheus"})
			r.fact(inventory.KindTelemetry, "metrics-lib", "Micrometer Prometheus registry", "micrometer-registry-prometheus", line, inventory.Declared, nil)
		}
	}
}

// Patterns lists the files the JVM config extractor reads.
func (*Config) Patterns() []string {
	return []string{"application*.properties", "application*.yml", "bootstrap*.yml", "pom.xml", "build.gradle", "build.gradle.kts"}
}

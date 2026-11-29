package csharp

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Config reads ASP.NET Core appsettings*.json files, where most .NET
// services keep connection strings, Kestrel endpoints and client URLs.
type Config struct{}

// NewConfig returns the appsettings extractor.
func NewConfig() *Config { return &Config{} }

func (*Config) Name() string     { return "dotnet-config" }
func (*Config) Language() string { return ".NET config" }

var settingsRe = regexp.MustCompile(`^appsettings(\.[\w-]+)?\.json$`)

func (*Config) Match(p string, includeTests bool) bool {
	if (!includeTests && isTest(p)) || ignore(p) {
		return false
	}
	return settingsRe.MatchString(path.Base(p))
}

type entry struct {
	key, val string
	line     int
}

func (c *Config) Extract(_ context.Context, f extract.File) (extract.Result, error) {
	var doc yaml.Node
	r := &cfgResult{file: f}
	// JSON is close enough to YAML once comments are gone, and yaml.v3
	// keeps line numbers.
	if err := yaml.Unmarshal(stripComments(f.Src), &doc); err != nil {
		return r.res, fmt.Errorf("appsettings: %w", err)
	}
	var es []entry
	flatten(&doc, "", &es)
	r.apply(es)
	return r.res, nil
}

// stripComments blanks // and /* */ comments outside strings, keeping
// newlines so line numbers stay right.
func stripComments(src []byte) []byte {
	out := bytes.Clone(src)
	inStr, esc := false, false
	for i := 0; i < len(out); i++ {
		ch := out[i]
		switch {
		case inStr:
			switch {
			case esc:
				esc = false
			case ch == '\\':
				esc = true
			case ch == '"':
				inStr = false
			}
		case ch == '"':
			inStr = true
		case ch == '/' && i+1 < len(out) && out[i+1] == '/':
			for ; i < len(out) && out[i] != '\n'; i++ {
				out[i] = ' '
			}
		case ch == '/' && i+1 < len(out) && out[i+1] == '*':
			for ; i < len(out) && (out[i] != '*' || i+1 >= len(out) || out[i+1] != '/'); i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			if i+1 < len(out) {
				out[i], out[i+1] = ' ', ' '
				i++
			}
		}
	}
	return out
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
				k = prefix + ":" + k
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
		for i, c := range n.Content {
			if c.Kind == yaml.ScalarNode {
				vals = append(vals, c.Value)
				continue
			}
			flatten(c, fmt.Sprintf("%s:%d", prefix, i), out)
		}
		if len(vals) > 0 {
			*out = append(*out, entry{key: prefix, val: strings.Join(vals, ","), line: n.Line})
		}
	}
}

type cfgResult struct {
	file extract.File
	res  extract.Result
}

func (r *cfgResult) fact(k inventory.Kind, cat, name, detail string, line int, conf inventory.Confidence, attrs map[string]string) {
	r.res.Facts = append(r.res.Facts, inventory.Fact{
		Kind: k, Category: cat, Name: name, Detail: detail, Attrs: attrs,
		Location: inventory.Location{File: r.file.Path, Line: line},
		Package:  r.file.Package, Confidence: conf, Extractor: "dotnet-config",
	})
}

func (r *cfgResult) apply(es []entry) {
	h, d := inventory.Heuristic, inventory.Declared
	for _, e := range es {
		lk := strings.ToLower(e.key)
		parts := strings.Split(lk, ":")
		last := parts[len(parts)-1]
		attrs := map[string]string{"key": e.key}
		switch {
		case parts[0] == "connectionstrings" && len(parts) == 2:
			cat, target := ConnTarget(last, e.val)
			r.fact(inventory.KindDependency, cat, target, e.key, e.line, d, attrs)
		case parts[0] == "kestrel" && last == "url":
			cat := "http"
			if strings.Contains(lk, "grpc") {
				cat = "grpc"
			}
			r.fact(inventory.KindListener, cat, extract.RedactURL(e.val), e.key, e.line, d, attrs)
		case lk == "urls" || lk == "http_ports" || lk == "https_ports":
			for _, u := range strings.Split(e.val, ";") {
				if u = strings.TrimSpace(u); u != "" {
					r.fact(inventory.KindListener, "http", extract.RedactURL(u), e.key, e.line, d, attrs)
				}
			}
		case parts[0] == "featuremanagement" && len(parts) == 2:
			r.fact(inventory.KindConfig, "feature-flag", e.key[len("FeatureManagement:"):], e.key, e.line, d, attrs)
		case strings.HasSuffix(last, "bootstrapservers"):
			r.fact(inventory.KindDependency, "kafka", e.val, e.key, e.line, d, attrs)
		case strings.Contains(last, "timeout") && e.val != "" && e.val != "0" && e.val != "-1" && e.val != "00:00:00":
			r.fact(inventory.KindResilience, "timeout", e.val, e.key, e.line, h, attrs)
		case last == "maxretries" || last == "retrycount" || last == "maxretryattempts" || last == "retries":
			r.fact(inventory.KindResilience, "retry", e.val, e.key, e.line, h, attrs)
		case (strings.HasSuffix(last, "url") || strings.HasSuffix(last, "uri") || strings.HasSuffix(last, "baseaddress") || last == "endpoint" || last == "address") &&
			(strings.HasPrefix(e.val, "http://") || strings.HasPrefix(e.val, "https://")):
			r.fact(inventory.KindDependency, "http", extract.RedactURL(e.val), e.key, e.line, h, attrs)
		}
	}
}

// ConnTarget guesses the store behind a connection string and returns its
// host, never the credentials. name is the ConnectionStrings key.
func ConnTarget(name, v string) (cat, target string) {
	lv := strings.ToLower(v)
	if i := strings.Index(lv, "://"); i > 0 {
		scheme := lv[:i]
		cat = map[string]string{"mongodb": "mongodb", "mongodb+srv": "mongodb", "redis": "redis", "rediss": "redis",
			"amqp": "amqp", "amqps": "amqp", "postgres": "postgres", "postgresql": "postgres", "mysql": "mysql", "http": "http", "https": "http"}[scheme]
		if cat == "" {
			cat = "datastore"
		}
		return cat, extract.RedactURL(v)
	}
	kv := map[string]string{}
	for _, p := range strings.Split(v, ";") {
		if k, val, ok := strings.Cut(p, "="); ok {
			kv[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(val)
		}
	}
	host := ""
	for _, k := range []string{"host", "server", "data source", "datasource", "address", "addr", "endpoint", "hostname"} {
		if kv[k] != "" {
			host = kv[k]
			break
		}
	}
	switch {
	case strings.Contains(name, "redis") || (len(kv) == 0 && strings.Contains(v, ":6379")):
		cat = "redis"
	case strings.Contains(name, "mongo"):
		cat = "mongodb"
	case strings.Contains(name, "rabbit") || strings.Contains(name, "amqp"):
		cat = "amqp"
	case strings.Contains(name, "servicebus") || kv["endpoint"] != "" && strings.Contains(lv, "servicebus"):
		cat = "queue"
	case kv["host"] != "" || strings.Contains(name, "postgres") || strings.Contains(name, "npgsql"):
		cat = "postgres"
	case strings.Contains(name, "mysql") || kv["uid"] != "" && kv["port"] == "3306":
		cat = "mysql"
	case strings.HasSuffix(host, ".db") || strings.HasSuffix(host, ".sqlite"):
		cat = "sqlite"
	case kv["server"] != "" || kv["data source"] != "":
		cat = "sql"
	default:
		cat = "datastore"
	}
	if host == "" && (len(kv) == 0 || cat == "redis") {
		// StackExchange.Redis style: host:port,password=...
		host = strings.TrimSpace(strings.Split(v, ",")[0])
	}
	host = strings.TrimPrefix(host, "tcp:")
	if host == "" {
		host = name
	}
	return cat, host
}

// Patterns lists the files the appsettings extractor reads.
func (*Config) Patterns() []string { return []string{"appsettings*.json"} }

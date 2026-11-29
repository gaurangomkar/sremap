package golang

import (
	"go/ast"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// composite handles struct literals of well known types.
func (fc *fileCtx) composite(cl *ast.CompositeLit) {
	p, typ, ok := fc.pkgRef(cl.Type)
	if !ok {
		return
	}
	fs := fields(cl)
	timeout := func(field, label string) {
		if v, ok := fs[field]; ok {
			fc.add(inventory.KindResilience, "timeout", fc.text(v), label+"."+field, v, inventory.Declared, map[string]string{"field": field})
		}
	}
	switch {
	case p == "net/http" && typ == "Client":
		if _, ok := fs["Timeout"]; ok {
			timeout("Timeout", "http.Client")
			return
		}
		sev, extra := inventory.Medium, ""
		if fc.assignsField("Timeout") {
			sev, extra = inventory.Low, " A .Timeout assignment exists elsewhere in this file, so this may be set later."
		}
		fc.gap("http-client-no-timeout", sev,
			"http.Client created without Timeout. Requests can hang if the upstream stops responding."+extra, cl)
	case p == "net/http" && typ == "Transport":
		for _, f := range []string{"ResponseHeaderTimeout", "TLSHandshakeTimeout", "IdleConnTimeout", "ExpectContinueTimeout"} {
			timeout(f, "http.Transport")
		}
	case p == "net/http" && typ == "Server":
		for _, f := range []string{"ReadTimeout", "ReadHeaderTimeout", "WriteTimeout", "IdleTimeout"} {
			timeout(f, "http.Server")
		}
		if addr, ok := fs["Addr"]; ok {
			fc.add(inventory.KindListener, "http", fc.valueOrText(addr), "http.Server.Addr", addr, inventory.Declared, nil)
		}
		_, rt := fs["ReadTimeout"]
		_, rht := fs["ReadHeaderTimeout"]
		if !rt && !rht && !fc.assignsField("ReadHeaderTimeout") && !fc.assignsField("ReadTimeout") {
			fc.gap("http-server-no-read-timeout", inventory.Medium,
				"http.Server has neither ReadHeaderTimeout nor ReadTimeout, so slow clients can hold connections open.", cl)
		}
	case p == "crypto/tls" && typ == "Config":
		if v, ok := fs["InsecureSkipVerify"]; ok && fc.text(v) == "true" {
			fc.gap("tls-verify-disabled", inventory.Medium,
				"tls.Config sets InsecureSkipVerify, so certificates are not checked and the connection can be intercepted. Fine in a test, risky anywhere else.", cl)
		}
	case p == "net" && typ == "Dialer":
		timeout("Timeout", "net.Dialer")
	case isRedis(p) && (typ == "Options" || typ == "ClusterOptions" || typ == "UniversalOptions" || typ == "FailoverOptions"):
		for _, f := range []string{"DialTimeout", "ReadTimeout", "WriteTimeout", "PoolTimeout"} {
			timeout(f, "redis."+typ)
		}
		if v, ok := fs["MaxRetries"]; ok {
			fc.add(inventory.KindResilience, "retry", fc.text(v), "redis."+typ+".MaxRetries", v, inventory.Declared, nil)
		}
		if v, ok := fs["Addr"]; ok {
			fc.add(inventory.KindDependency, "redis", fc.valueOrText(v), "redis."+typ+".Addr", v, inventory.Declared, nil)
		}
	case p == "github.com/sony/gobreaker" || p == "github.com/sony/gobreaker/v2":
		if typ == "Settings" {
			if v, ok := fs["Timeout"]; ok {
				fc.add(inventory.KindResilience, "circuit-breaker", "open state timeout "+fc.text(v), "gobreaker.Settings.Timeout", v, inventory.Declared, nil)
			}
		}
	case p == "github.com/segmentio/kafka-go" && (typ == "Writer" || typ == "Reader" || typ == "Dialer"):
		if _, ok := fs["Addr"]; ok || typ == "Writer" {
			fc.add(inventory.KindDependency, "kafka", "Kafka "+typ, "kafka."+typ, cl, inventory.Declared, nil)
		}
		timeout("Timeout", "kafka."+typ)
		timeout("WriteTimeout", "kafka."+typ)
		timeout("ReadTimeout", "kafka."+typ)
	}
}

func isRedis(p string) bool {
	return hasPrefix(p, "github.com/redis/go-redis") || hasPrefix(p, "github.com/go-redis/redis")
}

func hasPrefix(p, pre string) bool { return p == pre || len(p) > len(pre) && p[:len(pre)+1] == pre+"/" }

// selector catches uses of http.DefaultClient that aren't calls.
func (fc *fileCtx) selector(s *ast.SelectorExpr, stack []ast.Node) {
	p, name, ok := fc.pkgRef(s)
	if !ok || p != "net/http" || name != "DefaultClient" {
		return
	}
	fc.add(inventory.KindDependency, "http", "http.DefaultClient", "http.DefaultClient", s, inventory.Declared, nil)
	fc.gap("default-http-client", inventory.Medium,
		"http.DefaultClient has no timeout. A slow upstream can hang this call forever.", s)
}

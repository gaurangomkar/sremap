package php

import (
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var hooks = []func(*syntax.File){pdo, curlOptions, awsClients, entry, laravelDatabase}

var pdoCats = map[string]string{"pgsql": "postgres", "mysql": "mysql", "sqlite": "sqlite", "sqlsrv": "sql", "dblib": "sql", "oci": "oracle", "odbc": "sql"}

// pdo reports new PDO('pgsql:host=db;dbname=app') as postgres on db. The
// DSN can carry a password, so only the driver and host are kept.
func pdo(f *syntax.File) {
	for _, c := range f.Calls {
		if !c.New || c.Callee != "PDO" {
			continue
		}
		cat, target := "sql", "PDO"
		p := c.Positional()
		if len(p) > 0 {
			if s, ok := f.String(p[0]); ok {
				driver, rest, _ := strings.Cut(s, ":")
				if pc := pdoCats[driver]; pc != "" {
					cat = pc
				}
				for _, kv := range strings.Split(rest, ";") {
					if k, v, ok := strings.Cut(kv, "="); ok && strings.TrimSpace(k) == "host" {
						target = strings.TrimSpace(v)
					}
				}
				if p[0].Dynamic && strings.Contains(target, "{") {
					target = "PDO (" + driver + ")"
				}
			}
		}
		f.Fact(inventory.KindDependency, cat, target, "new PDO", c.Line, inventory.Declared, map[string]string{"call": "PDO"})
	}
}

// curlOptions reads curl_setopt timeouts and TLS switches.
func curlOptions(f *syntax.File) {
	for _, c := range f.Calls {
		var opts []syntax.Arg
		switch c.Callee {
		case "curl_setopt":
			p := c.Positional()
			if len(p) < 3 {
				continue
			}
			opts = []syntax.Arg{{Key: p[1].Text, Val: p[2]}}
		case "curl_setopt_array":
			p := c.Positional()
			if len(p) > 1 {
				opts = p[1].Pairs
			}
			for _, a := range c.Args {
				if a.Key != "" {
					opts = append(opts, a)
				}
			}
		default:
			continue
		}
		for _, o := range opts {
			switch o.Key {
			case "CURLOPT_TIMEOUT", "CURLOPT_TIMEOUT_MS", "CURLOPT_CONNECTTIMEOUT", "CURLOPT_CONNECTTIMEOUT_MS":
				f.Fact(inventory.KindResilience, "timeout", f.Plain(o.Val), "curl "+o.Key, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
			case "CURLOPT_SSL_VERIFYPEER", "CURLOPT_SSL_VERIFYHOST":
				if t := strings.ToLower(o.Val.Text); t == "false" || t == "0" {
					f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, c.Line)
				}
			}
		}
	}
}

var awsRe = regexp.MustCompile(`^Aws\.([A-Za-z0-9]+)\.([A-Za-z0-9]+)Client$`)

func awsClients(f *syntax.File) {
	for _, c := range f.Calls {
		if m := awsRe.FindStringSubmatch(c.Callee); m != nil && c.New {
			f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+strings.ToLower(m[1]), c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
		}
	}
}

func entry(f *syntax.File) {
	if isEntry(f.Path) {
		f.Fact(inventory.KindEntrypoint, "main", f.Path, "front controller", 1, inventory.Declared, nil)
	}
}

var laravelDrivers = map[string]string{"pgsql": "postgres", "mysql": "mysql", "mariadb": "mysql", "sqlite": "sqlite", "sqlsrv": "sql"}

// laravelDatabase reads config/database.php, where Laravel keeps its
// database and Redis hosts as env('DB_HOST', '127.0.0.1') calls.
func laravelDatabase(f *syntax.File) {
	if !strings.HasSuffix(f.Path, "config/database.php") {
		return
	}
	driver := "sql"
	for _, c := range f.Calls {
		if c.Callee != "env" {
			continue
		}
		if name, ok := firstString(f, c); ok && name == "DB_CONNECTION" {
			if p := c.Positional(); len(p) > 1 {
				if d, ok := f.String(p[1]); ok && laravelDrivers[d] != "" {
					driver = laravelDrivers[d]
				}
			}
		}
	}
	for _, c := range f.Calls {
		if c.Callee != "env" {
			continue
		}
		name, ok := firstString(f, c)
		if !ok {
			continue
		}
		cat := ""
		switch name {
		case "DB_HOST":
			cat = driver
		case "REDIS_HOST":
			cat = "redis"
		default:
			continue
		}
		attrs := map[string]string{"dynamic": "true", "env": name}
		if p := c.Positional(); len(p) > 1 {
			if d, ok := f.String(p[1]); ok {
				attrs["default"] = d
			}
		}
		f.Fact(inventory.KindDependency, cat, "{"+name+"}", "env('"+name+"') in config/database.php", c.Line, inventory.Declared, attrs)
	}
}

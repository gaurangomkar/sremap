package jvm

import (
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var hooks = []func(*syntax.File){awsClients, springValue, jdbcURLs}

var awsRe = regexp.MustCompile(`^(?:software\.amazon\.awssdk\.services|com\.amazonaws\.services|aws\.sdk\.kotlin\.services)\.([a-z0-9]+)\.`)

// awsClients reports AWS SDK clients from the service package of the
// builder: software.amazon.awssdk.services.s3.S3Client.builder() is s3.
func awsClients(f *syntax.File) {
	for _, c := range f.Calls {
		m := awsRe.FindStringSubmatch(c.Callee)
		if m == nil {
			continue
		}
		if !strings.Contains(c.Callee, "Client") && !strings.Contains(c.Callee, "Builder") {
			continue
		}
		f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+m[1], c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
	}
}

var placeholderRe = regexp.MustCompile(`\$\{([^:}]+)(?::([^}]*))?\}`)

// springValue reports @Value("${key:default}") as a config key.
func springValue(f *syntax.File) {
	for _, c := range f.Calls {
		if !c.Annotation || (c.Callee != "Value" && !strings.HasSuffix(c.Callee, ".Value")) || !f.HasImport("org.springframework") {
			continue
		}
		p := c.Positional()
		if len(p) == 0 {
			if v, ok := f.Lookup(c, syntax.R(syntax.K("value"))); ok {
				p = append(p, v)
			}
		}
		if len(p) == 0 {
			continue
		}
		s, _ := f.String(p[0])
		for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
			attrs := map[string]string{"source": "@Value"}
			if m[2] != "" {
				attrs["default"] = extract.RedactURL(m[2])
			}
			f.Fact(inventory.KindConfig, "config-key", m[1], "@Value", c.Line, inventory.Declared, attrs)
		}
	}
}

// jdbcURLs reports JDBC URL literals passed to DriverManager, Hikari or a
// DataSource builder.
func jdbcURLs(f *syntax.File) {
	for _, c := range f.Calls {
		switch c.Method {
		case "getConnection", "setJdbcUrl", "setUrl", "url", "jdbcUrl":
		default:
			continue
		}
		for _, p := range c.Positional() {
			s, ok := f.String(p)
			if !ok || !strings.HasPrefix(s, "jdbc:") {
				continue
			}
			cat, target := JDBCTarget(s)
			f.Fact(inventory.KindDependency, cat, target, c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
			break
		}
	}
}

var jdbcRe = regexp.MustCompile(`^jdbc:([a-z0-9]+)(?::[a-z]+)*:(?://)?([^/;?]*)`)

// JDBCTarget turns a JDBC URL into a category and a host, dropping the
// database name, user and any parameters that may hold a password.
func JDBCTarget(u string) (category, target string) {
	m := jdbcRe.FindStringSubmatch(u)
	if m == nil {
		return "sql", "JDBC"
	}
	cat := "sql"
	switch m[1] {
	case "postgresql":
		cat = "postgres"
	case "mysql", "mariadb":
		cat = "mysql"
	case "sqlite":
		cat = "sqlite"
	case "sqlserver", "oracle", "h2", "db2":
		cat = "sql"
	}
	host := m[2]
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if host == "" || !strings.Contains(u, "//") {
		// jdbc:h2:mem:test, jdbc:sqlite:file.db: no host to show
		host = m[1]
	}
	if strings.Contains(host, "${") {
		return cat, "{" + host + "}"
	}
	return cat, host
}

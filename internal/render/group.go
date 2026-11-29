package render

import (
	"regexp"
	"sort"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// group is a set of facts that read as one row, e.g. every file that
// imports zap.
type group struct {
	Key   string
	First inventory.Fact
	Locs  []inventory.Location
	Pkgs  []string
}

// groupBy merges facts with the same key, keeping first-seen order.
func groupBy(facts []inventory.Fact, key func(inventory.Fact) string) []*group {
	idx := map[string]*group{}
	var out []*group
	for _, f := range facts {
		k := key(f)
		g, ok := idx[k]
		if !ok {
			g = &group{Key: k, First: f}
			idx[k] = g
			out = append(out, g)
		}
		g.Locs = append(g.Locs, f.Location)
		if !contains(g.Pkgs, f.Package) {
			g.Pkgs = append(g.Pkgs, f.Package)
		}
	}
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func filter(facts []inventory.Fact, keep func(inventory.Fact) bool) []inventory.Fact {
	var out []inventory.Fact
	for _, f := range facts {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

func isDynamic(f inventory.Fact) bool { return f.Attrs["dynamic"] == "true" }

// depLabel is the name used for a dependency in tables and the diagram.
// A URL with a literal host shows the host even when the path is built at
// runtime; a target read from an env var names the variable; anything
// else built at runtime collapses into one label per kind of store.
func depLabel(f inventory.Fact) string {
	if f.Category == "http" || f.Category == "grpc" {
		if h := host(f.Name); h != "" && !strings.ContainsAny(h, "{}") {
			return h
		}
	}
	if isDynamic(f) {
		if v := envRef(f); v != "" {
			return storeName(f.Category) + " (host from " + v + ")"
		}
		return storeName(f.Category) + " (target from runtime config)"
	}
	return f.Name
}

// envRef returns the env var a dynamic target comes from, if it is plain.
func envRef(f inventory.Fact) string {
	if v := f.Attrs["env"]; v != "" {
		return v
	}
	n := strings.TrimSuffix(strings.TrimPrefix(f.Name, "{"), "}")
	if n != f.Name && envName.MatchString(n) {
		return n
	}
	return ""
}

var envName = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)

var storeNames = map[string]string{
	"http": "HTTP", "grpc": "gRPC", "postgres": "PostgreSQL", "mysql": "MySQL", "sqlite": "SQLite",
	"sql": "SQL database", "redis": "Redis", "memcached": "Memcached", "mongodb": "MongoDB",
	"kafka": "Kafka", "amqp": "RabbitMQ", "nats": "NATS", "queue": "Queue", "pubsub": "Pub/Sub",
	"aws": "AWS", "gcp": "Google Cloud", "elasticsearch": "Elasticsearch", "cassandra": "Cassandra",
	"smtp": "SMTP", "datastore": "Data store", "clickhouse": "ClickHouse", "snowflake": "Snowflake",
}

func storeName(cat string) string {
	if n, ok := storeNames[cat]; ok {
		return n
	}
	if cat == "" {
		return "Dependency"
	}
	return strings.ToUpper(cat[:1]) + cat[1:]
}

func host(u string) string {
	_, rest, ok := strings.Cut(u, "://")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func sortedKeys(m map[string]int) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

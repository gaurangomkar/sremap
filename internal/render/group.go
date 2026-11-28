package render

import (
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
// Runtime targets (URLs built from config) collapse into one label per
// client type.
func depLabel(f inventory.Fact) string {
	if isDynamic(f) {
		return strings.ToUpper(f.Category) + " (target from runtime config)"
	}
	if f.Category == "http" || f.Category == "grpc" {
		if h := host(f.Name); h != "" {
			return h
		}
	}
	return f.Name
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

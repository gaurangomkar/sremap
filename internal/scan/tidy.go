package scan

import (
	"fmt"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// sqlFamily lists the categories a generic "sql" fact can stand for.
var sqlFamily = map[string]bool{"sql": true, "postgres": true, "mysql": true, "sqlite": true}

func sameStore(a, b string) bool {
	return a == b || (sqlFamily[a] && sqlFamily[b])
}

// tidy drops facts that repeat what another fact already says better:
//
//   - a dependency known only from an import, when the same package also
//     has a call that names a target of the same kind (lib/pq next to
//     sql.Open("postgres", ...) adds nothing)
//   - an endpoint matched by a heuristic, when a declared rule found the
//     same path on the same line
func tidy(inv *inventory.Inventory) {
	called := map[string]bool{} // package|category
	declared := map[string]bool{}
	for _, f := range inv.Facts {
		switch f.Kind {
		case inventory.KindDependency:
			if f.Attrs["source"] != "import" {
				called[f.Package+"|"+f.Category] = true
			}
		case inventory.KindEndpoint:
			if f.Confidence == inventory.Declared {
				declared[endpointKey(f)] = true
			}
		}
	}
	out := inv.Facts[:0]
	for _, f := range inv.Facts {
		switch f.Kind {
		case inventory.KindDependency:
			if f.Attrs["source"] == "import" && hasCall(called, f.Package, f.Category) {
				continue
			}
		case inventory.KindEndpoint:
			if f.Confidence == inventory.Heuristic && declared[endpointKey(f)] {
				continue
			}
		}
		out = append(out, f)
	}
	inv.Facts = out
}

func hasCall(called map[string]bool, pkg, cat string) bool {
	for c := range sqlFamily {
		if sameStore(cat, c) && called[pkg+"|"+c] {
			return true
		}
	}
	return called[pkg+"|"+cat]
}

func endpointKey(f inventory.Fact) string {
	return fmt.Sprintf("%s|%s|%d", f.Name, f.Location.File, f.Location.Line)
}

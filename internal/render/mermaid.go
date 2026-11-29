package render

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// maxDiagramPackages keeps the diagram readable on large repos.
const maxDiagramPackages = 40

// Mermaid writes a left-to-right graph: clients call the service, the
// service is made of packages, and packages call dependencies.
func Mermaid(w io.Writer, inv *inventory.Inventory) error {
	var b strings.Builder
	b.WriteString("graph LR\n")
	svc := "svc"
	fmt.Fprintf(&b, "  %s[\"%s\"]\n", svc, label(inv.Service))

	if inv.Count(inventory.KindEndpoint) > 0 || inv.Count(inventory.KindListener) > 0 {
		var roles []string
		seen := map[string]bool{}
		for _, f := range inv.ByKind(inventory.KindEndpoint) {
			r := f.Attrs["role"]
			if r != "" && !seen[r] {
				seen[r] = true
				roles = append(roles, r)
			}
		}
		sort.Strings(roles)
		fmt.Fprintf(&b, "  clients((\"clients\")) -->|\"%s\"| %s\n", label(strings.Join(roles, ", ")), svc)
	}

	deps := inv.ByKind(inventory.KindDependency)
	byPkg := map[string][]inventory.Fact{}
	var pkgs []string
	for _, f := range deps {
		if _, ok := byPkg[f.Package]; !ok {
			pkgs = append(pkgs, f.Package)
		}
		byPkg[f.Package] = append(byPkg[f.Package], f)
	}
	sort.Strings(pkgs)
	hidden := 0
	if len(pkgs) > maxDiagramPackages {
		hidden = len(pkgs) - maxDiagramPackages
		pkgs = pkgs[:maxDiagramPackages]
	}

	depIDs := map[string]string{}
	var depOrder []string
	edges := map[string]bool{}
	for i, p := range pkgs {
		pid := fmt.Sprintf("p%d", i)
		fmt.Fprintf(&b, "  %s[\"%s\"]\n", pid, label(p))
		fmt.Fprintf(&b, "  %s --> %s\n", svc, pid)
		for _, f := range byPkg[p] {
			key := f.Category + "|" + depLabel(f)
			did, ok := depIDs[key]
			if !ok {
				did = fmt.Sprintf("d%d", len(depIDs))
				depIDs[key] = did
				depOrder = append(depOrder, key)
			}
			e := pid + "->" + did
			if !edges[e] {
				edges[e] = true
				fmt.Fprintf(&b, "  %s --> %s\n", pid, did)
			}
		}
	}
	for _, key := range depOrder {
		cat, name, _ := strings.Cut(key, "|")
		fmt.Fprintf(&b, "  %s[(\"%s<br/>%s\")]\n", depIDs[key], label(name), label(cat))
	}
	if hidden > 0 {
		fmt.Fprintf(&b, "  more[\"%d more packages, see inventory.json\"]\n  %s -.-> more\n", hidden, svc)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// label escapes text for a quoted Mermaid label.
func label(s string) string {
	return mermaidEsc.Replace(s)
}

var mermaidEsc = strings.NewReplacer(`"`, "#quot;", "<", "#lt;", ">", "#gt;", "\n", " ")

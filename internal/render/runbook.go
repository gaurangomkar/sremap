package render

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Section is one part of the draft runbook. Body is markdown.
type Section struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// signalMetric picks metric names that usually matter during an incident.
var signalMetric = regexp.MustCompile(`(?i)(error|fail|invalid|dropped|reject|exceeded|timeout|duration|latency|seconds|_ms$|millis|in_flight|inflight|pending|backlog|lag|queue|retr|throttl|saturat|5xx)`)

// Runbook builds a draft runbook from the inventory using fixed templates.
// It never says anything the inventory does not support.
func Runbook(inv *inventory.Inventory, opt Options) []Section {
	base := linkBase(inv, opt)
	eps := inv.ByKind(inventory.KindEndpoint)
	byRole := func(roles ...string) []inventory.Fact {
		return filter(eps, func(f inventory.Fact) bool { return contains(roles, f.Attrs["role"]) && f.Category == "http" })
	}
	var out []Section

	// Is it up?
	var b strings.Builder
	live := byRole("liveness", "health")
	if len(live) == 0 {
		b.WriteString("No health or liveness route was found. Check the process directly and see the gaps section.\n")
	} else {
		b.WriteString("Hit the liveness route. A failure here means the process is up but unhealthy, or not up at all.\n\n")
		for _, g := range groupBy(live, func(f inventory.Fact) string { return f.Name }) {
			fmt.Fprintf(&b, "- `curl -fsS http://<host>:<port>%s` (%s)\n", g.Key, cites(base, g.Locs, 2))
		}
	}
	out = append(out, Section{"Is it up?", b.String()})

	// Is it ready?
	b.Reset()
	ready := byRole("readiness")
	if len(ready) == 0 {
		b.WriteString("No readiness route was found, so the liveness check above is all there is.\n")
	} else {
		b.WriteString("The readiness route tells you whether it should receive traffic yet.\n\n")
		for _, g := range groupBy(ready, func(f inventory.Fact) string { return f.Name }) {
			fmt.Fprintf(&b, "- `curl -fsS http://<host>:<port>%s` (%s)\n", g.Key, cites(base, g.Locs, 2))
		}
	}
	out = append(out, Section{"Is it ready?", b.String()})

	// Metrics to look at first
	b.Reset()
	var picked []inventory.Fact
	for _, f := range inv.ByKind(inventory.KindMetric) {
		if signalMetric.MatchString(f.Name) && !strings.Contains(f.Name, "{") {
			picked = append(picked, f)
		}
	}
	metricsRoute := byRole("metrics")
	switch {
	case inv.Count(inventory.KindMetric) == 0:
		b.WriteString("No metrics were found.\n")
	default:
		if len(metricsRoute) > 0 {
			fmt.Fprintf(&b, "Metrics are served on `%s` (%s). ", metricsRoute[0].Name, cite(base, metricsRoute[0].Location))
		}
		fmt.Fprintf(&b, "%s in total. These names suggest errors, saturation or latency, so start with them:\n\n", plural(inv.Count(inventory.KindMetric), "metric"))
		for i, f := range picked {
			if i == 10 {
				fmt.Fprintf(&b, "- and %d more in the metrics table\n", len(picked)-10)
				break
			}
			fmt.Fprintf(&b, "- `%s` (%s, %s)\n", f.Name, f.Attrs["type"], cite(base, f.Location))
		}
		if len(picked) == 0 {
			b.WriteString("- none matched; see the metrics table\n")
		}
	}
	out = append(out, Section{"Metrics to check first", b.String()})

	// Dependencies
	b.Reset()
	deps := inv.ByKind(inventory.KindDependency)
	if len(deps) == 0 {
		b.WriteString("No outbound dependencies were found.\n")
	} else {
		b.WriteString("When requests fail or slow down, check these in turn. Timeouts set in the same file are listed (or in the same package when the file sets none) so you know how long a call can hang.\n\n")
		timeouts := filter(inv.ByKind(inventory.KindResilience), func(f inventory.Fact) bool {
			return f.Category == "timeout" && !strings.HasPrefix(f.Detail, "http.Server.")
		})
		for _, g := range groupBy(deps, depLabel) {
			var tos []string
			files := map[string]bool{}
			for _, l := range g.Locs {
				files[l.File] = true
			}
			for _, t := range timeouts {
				if files[t.Location.File] {
					tos = append(tos, fmt.Sprintf("`%s` (%s)", t.Name, cite(base, t.Location)))
				}
			}
			label := ". Timeouts: "
			if len(tos) == 0 {
				for _, t := range timeouts {
					if contains(g.Pkgs, t.Package) {
						tos = append(tos, fmt.Sprintf("`%s` (%s)", t.Name, cite(base, t.Location)))
					}
				}
				label = ". None in the same file; elsewhere in the package: "
			}
			line := fmt.Sprintf("- **%s** (%s) used in %s", g.Key, g.First.Category, strings.Join(quoteAll(g.Pkgs), ", "))
			if len(tos) > 0 {
				if len(tos) > 3 {
					tos = append(tos[:3], fmt.Sprintf("and %d more", len(tos)-3))
				}
				line += label + strings.Join(tos, ", ")
			} else {
				line += ". No timeout found in the same file or package"
			}
			b.WriteString(line + ".\n")
		}
	}
	out = append(out, Section{"Dependencies", b.String()})

	// Config
	b.Reset()
	envs := groupBy(filter(inv.ByKind(inventory.KindConfig), func(f inventory.Fact) bool { return f.Category == "env" }),
		func(f inventory.Fact) string { return f.Name })
	flags := filter(inv.ByKind(inventory.KindConfig), func(f inventory.Fact) bool { return f.Category == "flag" })
	if len(envs) == 0 && len(flags) == 0 {
		b.WriteString("No environment variables or flags were found.\n")
	} else {
		fmt.Fprintf(&b, "Before changing anything, compare the running config with the defaults. The code defines %s and reads %s.\n", plural(len(flags), "flag"), plural(len(envs), "environment variable"))
		if len(envs) > 0 {
			b.WriteString("\nEnvironment variables read at runtime:\n\n")
			for _, g := range envs {
				fmt.Fprintf(&b, "- `%s` (%s)\n", g.Key, cites(base, g.Locs, 2))
			}
		}
	}
	out = append(out, Section{"Configuration", b.String()})

	// Reload, debug
	b.Reset()
	if r := byRole("reload"); len(r) > 0 {
		fmt.Fprintf(&b, "- Config can be reloaded without a restart: `%s %s` (%s).\n", orDefault(r[0].Attrs["method"], "POST"), r[0].Name, cite(base, r[0].Location))
	}
	for _, g := range groupBy(filter(eps, func(f inventory.Fact) bool { return f.Attrs["role"] == "debug" }), func(f inventory.Fact) string { return f.Name }) {
		fmt.Fprintf(&b, "- Debug endpoint `%s` (%s). Useful for profiles and goroutine dumps; check it is not public.\n", g.Key, cites(base, g.Locs, 2))
	}
	if b.Len() == 0 {
		b.WriteString("No reload or debug endpoints were found.\n")
	}
	out = append(out, Section{"Reload and debugging", b.String()})
	return out
}

func quoteAll(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = "`" + v + "`"
	}
	return out
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

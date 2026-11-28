// Package inventory holds the facts sremap finds in a repository.
//
// Every fact points at a file and line so a reader can check it. Renderers
// and the optional LLM step only ever read from an Inventory; they never add
// facts of their own.
package inventory

import (
	"fmt"
	"sort"
)

// Kind groups facts into the sections of the report.
type Kind string

const (
	KindDependency Kind = "dependency" // outbound HTTP, gRPC, database, cache, queue
	KindResilience Kind = "resilience" // timeouts, retries, circuit breakers, rate limits
	KindConfig     Kind = "config"     // env vars, flags, config keys, feature flags
	KindMetric     Kind = "metric"     // Prometheus or OpenTelemetry instruments
	KindEndpoint   Kind = "endpoint"   // HTTP routes, health and readiness checks
	KindTelemetry  Kind = "telemetry"  // logging and tracing libraries
	KindListener   Kind = "listener"   // places the service opens a port
	KindEntrypoint Kind = "entrypoint" // main packages
)

// Confidence says how a fact was found.
type Confidence string

const (
	// Declared means a known API was called, e.g. prometheus.NewCounterVec.
	Declared Confidence = "declared"
	// Heuristic means the fact was matched on a method name or naming pattern
	// and may be wrong.
	Heuristic Confidence = "heuristic"
)

// Location is a file and line, relative to the scanned root.
type Location struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

func (l Location) String() string { return fmt.Sprintf("%s:%d", l.File, l.Line) }

// Fact is one thing sremap found.
type Fact struct {
	Kind       Kind              `json:"kind"`
	Category   string            `json:"category"`         // e.g. http, grpc, postgres, timeout, env, counter
	Name       string            `json:"name"`             // the main value: URL, env var, metric name, route
	Detail     string            `json:"detail,omitempty"` // free text, e.g. help string or duration expression
	Attrs      map[string]string `json:"attrs,omitempty"`  // extra structured values
	Location   Location          `json:"location"`
	Package    string            `json:"package,omitempty"` // directory of the file, relative to root
	Confidence Confidence        `json:"confidence"`
	Extractor  string            `json:"extractor"`
}

// Severity of a gap.
type Severity string

const (
	High   Severity = "high"
	Medium Severity = "medium"
	Low    Severity = "low"
	Info   Severity = "info"
)

// Gap is something an on-call engineer would want to know is missing or risky.
type Gap struct {
	Rule     string    `json:"rule"`
	Severity Severity  `json:"severity"`
	Message  string    `json:"message"`
	Location *Location `json:"location,omitempty"` // nil for repo-wide gaps
	Package  string    `json:"package,omitempty"`
}

// Inventory is the full result of a scan.
type Inventory struct {
	Tool      string         `json:"tool"`
	Version   string         `json:"version"`
	Service   string         `json:"service"`
	Root      string         `json:"root"`
	Commit    string         `json:"commit,omitempty"`
	RepoURL   string         `json:"repo_url,omitempty"`
	Languages map[string]int `json:"languages"` // files scanned per language
	Facts     []Fact         `json:"facts"`
	Gaps      []Gap          `json:"gaps"`
	Warnings  []string       `json:"warnings,omitempty"` // files that failed to parse etc.
}

// Count returns the number of facts of a kind.
func (inv *Inventory) Count(k Kind) int {
	n := 0
	for _, f := range inv.Facts {
		if f.Kind == k {
			n++
		}
	}
	return n
}

// ByKind returns the facts of a kind in stable order.
func (inv *Inventory) ByKind(k Kind) []Fact {
	var out []Fact
	for _, f := range inv.Facts {
		if f.Kind == k {
			out = append(out, f)
		}
	}
	return out
}

// Sort puts facts and gaps in a stable order so output diffs cleanly.
func (inv *Inventory) Sort() {
	sort.SliceStable(inv.Facts, func(i, j int) bool {
		a, b := inv.Facts[i], inv.Facts[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Location.File != b.Location.File {
			return a.Location.File < b.Location.File
		}
		if a.Location.Line != b.Location.Line {
			return a.Location.Line < b.Location.Line
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.Name < b.Name
	})
	rank := map[Severity]int{High: 0, Medium: 1, Low: 2, Info: 3}
	sort.SliceStable(inv.Gaps, func(i, j int) bool {
		a, b := inv.Gaps[i], inv.Gaps[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return locKey(a.Location) < locKey(b.Location)
	})
}

func locKey(l *Location) string {
	if l == nil {
		return ""
	}
	return fmt.Sprintf("%s:%09d", l.File, l.Line)
}

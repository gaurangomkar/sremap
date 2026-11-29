package scan

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

func TestTidy(t *testing.T) {
	loc := func(file string, line int) inventory.Location { return inventory.Location{File: file, Line: line} }
	inv := &inventory.Inventory{Facts: []inventory.Fact{
		{Kind: inventory.KindDependency, Category: "postgres", Name: "lib/pq", Package: "cmd", Attrs: map[string]string{"source": "import"}, Location: loc("cmd/main.go", 3)},
		{Kind: inventory.KindDependency, Category: "sql", Name: "postgres", Package: "cmd", Location: loc("cmd/main.go", 9)},
		{Kind: inventory.KindDependency, Category: "redis", Name: "go-redis", Package: "store", Attrs: map[string]string{"source": "import"}, Location: loc("store/s.go", 3)},
		{Kind: inventory.KindEndpoint, Category: "http", Name: "/metrics", Confidence: inventory.Heuristic, Location: loc("cmd/main.go", 20)},
		{Kind: inventory.KindEndpoint, Category: "http", Name: "/metrics", Confidence: inventory.Declared, Location: loc("cmd/main.go", 20)},
		{Kind: inventory.KindEndpoint, Category: "http", Name: "/healthz", Confidence: inventory.Heuristic, Location: loc("cmd/main.go", 21)},
	}}
	tidy(inv)
	var got []string
	for _, f := range inv.Facts {
		got = append(got, f.Name+"@"+string(f.Confidence))
	}
	want := []string{"postgres@", "go-redis@", "/metrics@declared", "/healthz@heuristic"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

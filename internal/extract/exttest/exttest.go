// Package exttest runs table-driven tests against an extractor. Each case
// is a small source file and the facts and gaps it should, and should not,
// produce.
package exttest

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract"
)

// Case is one snippet.
//
// Facts are written "kind/category name", optionally with a leading line
// number: "3 dependency/http https://api.example.com". Gaps are written
// "rule" or "rule@line".
type Case struct {
	Name string
	Path string // defaults to the extractor's usual file name
	Src  string

	Want   []string          // facts that must be there
	Not    []string          // facts that must not be there; a trailing * matches a prefix
	Attrs  map[string]string // attr checks: "fact key|attr" -> value
	Gaps   []string          // gaps that must be there
	NoGaps bool              // no gaps at all
	None   bool              // no facts and no gaps at all
}

// Run runs the cases with ex. path is used when a case has none.
func Run(t *testing.T, ex extract.Extractor, path string, cases []Case) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			p := c.Path
			if p == "" {
				p = path
			}
			res, err := ex.Extract(context.Background(), extract.File{Path: p, Package: ".", Src: []byte(c.Src)})
			if err != nil {
				t.Fatalf("extract: %v", err)
			}
			Check(t, res, c)
		})
	}
}

// Keys returns "line kind/category name" for every fact, sorted.
func Keys(res extract.Result) []string {
	var out []string
	for _, f := range res.Facts {
		out = append(out, fmt.Sprintf("%d %s/%s %s", f.Location.Line, f.Kind, f.Category, f.Name))
	}
	sort.Strings(out)
	return out
}

// Check compares one result with a case.
func Check(t *testing.T, res extract.Result, c Case) {
	t.Helper()
	keys := Keys(res)
	bare := map[string]bool{}
	full := map[string]bool{}
	attrs := map[string]map[string]string{}
	for _, f := range res.Facts {
		k := fmt.Sprintf("%s/%s %s", f.Kind, f.Category, f.Name)
		lk := fmt.Sprintf("%d %s", f.Location.Line, k)
		bare[k], full[lk] = true, true
		a := map[string]string{"detail": f.Detail, "confidence": string(f.Confidence)}
		for x, y := range f.Attrs {
			a[x] = y
		}
		attrs[k], attrs[lk] = a, a
	}
	dump := func() string { return "\n  got: " + strings.Join(keys, "\n       ") + "\n  gaps: " + gapList(res) }

	if c.None {
		if len(res.Facts) > 0 || len(res.Gaps) > 0 {
			t.Errorf("want nothing%s", dump())
		}
		return
	}
	for _, w := range c.Want {
		if w != "" && w[0] >= '0' && w[0] <= '9' {
			if !full[w] {
				t.Errorf("missing %q%s", w, dump())
			}
		} else if !bare[w] {
			t.Errorf("missing %q%s", w, dump())
		}
	}
	for _, n := range c.Not {
		for k := range bare {
			if k == n || (strings.HasSuffix(n, "*") && strings.HasPrefix(k, strings.TrimSuffix(n, "*"))) {
				t.Errorf("unexpected %q%s", k, dump())
			}
		}
	}
	for spec, want := range c.Attrs {
		key, attr, _ := strings.Cut(spec, "|")
		a, ok := attrs[key]
		if !ok {
			t.Errorf("attr check: no fact %q%s", key, dump())
			continue
		}
		if a[attr] != want {
			t.Errorf("%s: %s = %q, want %q", key, attr, a[attr], want)
		}
	}
	gaps := map[string]bool{}
	for _, g := range res.Gaps {
		gaps[g.Rule] = true
		if g.Location != nil {
			gaps[fmt.Sprintf("%s@%d", g.Rule, g.Location.Line)] = true
		}
	}
	for _, g := range c.Gaps {
		if !gaps[g] {
			t.Errorf("missing gap %q%s", g, dump())
		}
	}
	if c.NoGaps && len(res.Gaps) > 0 {
		t.Errorf("want no gaps%s", dump())
	}
}

func gapList(res extract.Result) string {
	var out []string
	for _, g := range res.Gaps {
		l := 0
		if g.Location != nil {
			l = g.Location.Line
		}
		out = append(out, fmt.Sprintf("%s@%d", g.Rule, l))
	}
	return strings.Join(out, ", ")
}

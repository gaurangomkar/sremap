package syntax

import (
	"fmt"
	"strings"

	ts "github.com/odvcencio/gotreesitter"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// File holds everything found in one source file while it is processed.
type File struct {
	Lang *Language
	G    *ts.Language
	Src  []byte
	Path string
	Pkg  string

	Imports  []Import
	Calls    []*Call
	Accesses []Access
	Assigns  []Assign
	// Consts maps file-level names to simple values, so a URL or metric
	// name held in a constant can still be shown.
	Consts map[string]Value
	// Stack holds the ancestors of the node being visited, outermost first.
	Stack []*ts.Node

	alias    map[string]string
	importOK map[string]bool
	res      extract.Result
	seen     map[string]bool
	matched  map[*Call][]inventory.Kind
	byRange  map[[2]uint32]*Call
	cache    map[uint32]string
}

func newFile(l *Language, g *ts.Language, f extract.File) *File {
	return &File{
		Lang: l, G: g, Src: f.Src, Path: f.Path, Pkg: f.Package,
		Consts:   map[string]Value{},
		alias:    map[string]string{},
		importOK: map[string]bool{},
		seen:     map[string]bool{},
		matched:  map[*Call][]inventory.Kind{},
		cache:    map[uint32]string{},
	}
}

// Type returns the node type.
func (f *File) Type(n *ts.Node) string {
	if n == nil {
		return ""
	}
	return n.Type(f.G)
}

// Text returns the node's source text.
func (f *File) Text(n *ts.Node) string { return n.Text(f.Src) }

// Field returns the child with the given field name, or nil.
func (f *File) Field(n *ts.Node, name string) *ts.Node {
	if n == nil {
		return nil
	}
	return n.ChildByFieldName(name, f.G)
}

// Named returns the named children of n.
func (f *File) Named(n *ts.Node) []*ts.Node {
	if n == nil {
		return nil
	}
	c := n.NamedChildCount()
	out := make([]*ts.Node, 0, c)
	for i := 0; i < c; i++ {
		if ch := n.NamedChild(i); ch != nil && f.Type(ch) != "comment" {
			out = append(out, ch)
		}
	}
	return out
}

// FirstOfType returns the first named child of one of the given types.
func (f *File) FirstOfType(n *ts.Node, types ...string) *ts.Node {
	for _, ch := range f.Named(n) {
		t := f.Type(ch)
		for _, want := range types {
			if t == want {
				return ch
			}
		}
	}
	return nil
}

// Line is the 1-based line of n.
func (f *File) Line(n *ts.Node) int {
	if n == nil {
		return 0
	}
	return int(n.StartPoint().Row) + 1
}

// Parent returns the nearest ancestor of n on the visit stack (n must be
// the node being visited), or nil.
func (f *File) Parent() *ts.Node {
	if len(f.Stack) == 0 {
		return nil
	}
	return f.Stack[len(f.Stack)-1]
}

// Short returns source text on one line, clipped to 100 characters.
func Short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 100 {
		s = s[:97] + "..."
	}
	return s
}

// AddImport records an import path.
func (f *File) AddImport(path string, n *ts.Node) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	f.Imports = append(f.Imports, Import{Path: path, Line: f.Line(n)})
}

// Alias says that local name refers to canonical, e.g. "np" -> "numpy"
// or "Counter" -> "prometheus_client.Counter".
func (f *File) Alias(local, canonical string) {
	if local != "" && canonical != "" && local != canonical {
		f.alias[local] = canonical
	}
}

// Canonical rewrites the first part of a dotted name through the alias map.
func (f *File) Canonical(dotted string) string {
	head, rest, has := strings.Cut(dotted, ".")
	if c, ok := f.alias[head]; ok {
		if has {
			return c + "." + rest
		}
		return c
	}
	return dotted
}

// AddCall records a call.
func (f *File) AddCall(c *Call) {
	if c = f.Prep(c); c == nil || c.Callee == "" {
		return
	}
	f.Calls = append(f.Calls, c)
}

// Prep fills in Method and Line. Adapters call it for calls they keep
// inside a Value, which are not recorded.
func (f *File) Prep(c *Call) *Call {
	if c == nil {
		return nil
	}
	if c.Method == "" {
		c.Method = c.Callee
		if i := strings.LastIndex(c.Callee, "."); i >= 0 {
			c.Method = c.Callee[i+1:]
		}
	}
	if c.Line == 0 && c.Node != nil {
		c.Line = f.Line(c.Node)
	}
	return c
}

// AddAccess records a keyed read such as process.env.X, with an optional
// default.
func (f *File) AddAccess(base, key string, n *ts.Node, def ...string) {
	if key == "" {
		return
	}
	a := Access{Base: base, Key: key, Node: n, Line: f.Line(n)}
	if len(def) > 0 {
		a.Default = def[0]
	}
	f.Accesses = append(f.Accesses, a)
}

// AddAssign records an assignment to a member.
func (f *File) AddAssign(target string, v Value, n *ts.Node) {
	m := target
	if i := strings.LastIndexAny(target, ".:>"); i >= 0 {
		m = target[i+1:]
	}
	f.Assigns = append(f.Assigns, Assign{Target: target, Member: m, Val: v, Node: n, Line: f.Line(n)})
}

// HasImport reports whether any import path equals or starts with one of
// the prefixes. An empty list is always true.
func (f *File) HasImport(prefixes ...string) bool {
	if len(prefixes) == 0 {
		return true
	}
	for _, p := range prefixes {
		ok, done := f.importOK[p]
		if !done {
			for _, im := range f.Imports {
				if underPrefix(im.Path, p) {
					ok = true
					break
				}
			}
			f.importOK[p] = ok
		}
		if ok {
			return true
		}
	}
	return false
}

// Fact adds a fact at line, skipping exact duplicates.
func (f *File) Fact(k inventory.Kind, cat, name, detail string, line int, conf inventory.Confidence, attrs map[string]string) {
	key := fmt.Sprintf("%s|%s|%s|%d", k, cat, name, line)
	if f.seen[key] {
		return
	}
	f.seen[key] = true
	if len(attrs) == 0 {
		attrs = nil
	}
	f.res.Facts = append(f.res.Facts, inventory.Fact{
		Kind: k, Category: cat, Name: name, Detail: detail, Attrs: attrs,
		Location: inventory.Location{File: f.Path, Line: line},
		Package:  f.Pkg, Confidence: conf, Extractor: f.Lang.ID,
	})
}

// Gap adds a file-level gap at line.
func (f *File) Gap(rule string, sev inventory.Severity, msg string, line int) {
	key := "gap|" + rule + "|" + fmt.Sprint(line)
	if f.seen[key] {
		return
	}
	f.seen[key] = true
	f.res.Gaps = append(f.res.Gaps, inventory.Gap{
		Rule: rule, Severity: sev, Message: msg,
		Location: &inventory.Location{File: f.Path, Line: line}, Package: f.Pkg,
	})
}

// String returns the string a value stands for: the literal itself, a
// constant it names, or the single string argument of a wrapper such as
// new Uri("...") or URI.create("...").
func (f *File) String(v Value) (string, bool) {
	switch v.Kind {
	case Str:
		return v.Str, true
	case Ident:
		if c, ok := f.Consts[v.Str]; ok && c.Kind == Str {
			return c.Str, true
		}
	case CallV:
		if v.Call != nil {
			if p := v.Call.Positional(); len(p) == 1 && p[0].Kind == Str {
				return p[0].Str, true
			}
		}
	}
	return "", false
}

// Show returns a value for display: the string when known, otherwise the
// source text in braces. The bool is true when the value is dynamic.
func (f *File) Show(v Value) (string, bool) {
	if s, ok := f.String(v); ok {
		return s, v.Dynamic
	}
	if v.Kind == Num || v.Kind == Bool {
		return v.Str, false
	}
	if c, ok := f.Consts[v.Str]; ok && v.Kind == Ident && (c.Kind == Num || c.Kind == Bool) {
		return c.Str, false
	}
	return "{" + v.Text + "}", true
}

// Plain returns the value's text without braces, for durations and other
// expressions shown as written.
func (f *File) Plain(v Value) string {
	if s, ok := f.String(v); ok {
		return s
	}
	if v.Kind == Ident {
		if c, ok := f.Consts[v.Str]; ok && c.Text != "" {
			return c.Text
		}
	}
	return v.Text
}

// underPrefix reports whether an import path is prefix or sits below it:
// "redis.asyncio" and "@aws-sdk/client-s3" count, "redisx" does not. A
// prefix ending in "/" or "." matches anything below it.
func underPrefix(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	if len(path) == len(prefix) || strings.HasSuffix(prefix, "/") || strings.HasSuffix(prefix, ".") || strings.HasSuffix(prefix, "-") {
		return true
	}
	switch path[len(prefix)] {
	case '/', '.', '_', ':', '\\':
		return true
	}
	return false
}

// Describe names a call for a detail column. A call on the result of
// another call, such as builder.rootUri(x).setConnectTimeout(y), is shown
// from the start of the chain rather than as "?.setConnectTimeout".
func (f *File) Describe(c *Call) string {
	if !strings.HasPrefix(c.Callee, "?.") {
		return c.Callee
	}
	root := c
	for i := 0; i < 20 && root.Recv != nil; i++ {
		r, ok := f.byRange[[2]uint32{root.Recv.StartByte(), root.Recv.EndByte()}]
		if !ok {
			break
		}
		root = r
	}
	if root == c || strings.HasPrefix(root.Callee, "?.") {
		return c.Callee
	}
	return root.Callee + "(...)." + c.Method
}

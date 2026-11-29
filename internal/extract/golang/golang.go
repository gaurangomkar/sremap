// Package golang finds operational facts in Go source using go/ast.
//
// It works on one file at a time and needs no type information, so it runs
// on any checkout without building it. The trade-off is that names are
// resolved from imports only: if a file imports net/http as http, then
// http.Get is treated as net/http's Get. Method calls on values (for example
// r.Get("/healthz", h)) are matched by name and marked as heuristic.
package golang

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Extractor implements extract.Extractor for Go.
type Extractor struct{}

// New returns the Go extractor.
func New() *Extractor { return &Extractor{} }

func (*Extractor) Name() string     { return "go" }
func (*Extractor) Language() string { return "Go" }

func (*Extractor) Match(p string, includeTests bool) bool {
	if !strings.HasSuffix(p, ".go") {
		return false
	}
	if !includeTests && strings.HasSuffix(p, "_test.go") {
		return false
	}
	return true
}

var generatedRe = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

// IsGenerated reports whether src carries the standard generated-code header.
func IsGenerated(src []byte) bool { return generatedRe.Match(src) }

// IsGenerated lets the scanner skip generated Go files by default.
func (*Extractor) IsGenerated(src []byte) bool { return IsGenerated(src) }

func (e *Extractor) Extract(ctx context.Context, f extract.File) (extract.Result, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, f.Path, f.Src, parser.ParseComments)
	if err != nil {
		return extract.Result{}, err
	}
	fc := newFileCtx(fset, file, f)
	fc.run()
	return fc.res, nil
}

// fileCtx carries the state for one file.
type fileCtx struct {
	fset    *token.FileSet
	file    *ast.File
	src     extract.File
	imports map[string]string // local name -> import path
	paths   map[string]bool   // import paths present
	consts  map[string]string // file-level string constants
	res     extract.Result
}

func newFileCtx(fset *token.FileSet, file *ast.File, src extract.File) *fileCtx {
	fc := &fileCtx{
		fset:    fset,
		file:    file,
		src:     src,
		imports: map[string]string{},
		paths:   map[string]bool{},
		consts:  map[string]string{},
	}
	for _, imp := range file.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		fc.paths[p] = true
		name := guessPkgName(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != "_" && name != "." {
			fc.imports[name] = p
		}
	}
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || (gd.Tok != token.CONST && gd.Tok != token.VAR) {
			continue
		}
		for _, s := range gd.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					if v, ok := stringLit(vs.Values[i]); ok {
						fc.consts[n.Name] = v
					}
				}
			}
		}
	}
	return fc
}

// knownPkgNames covers import paths whose package name can't be guessed from
// the last path element.
var knownPkgNames = map[string]string{
	"github.com/launchdarkly/go-server-sdk/v6": "ldclient",
	"github.com/launchdarkly/go-server-sdk/v7": "ldclient",
	"gopkg.in/launchdarkly/go-server-sdk.v5":   "ldclient",
	"github.com/Unleash/unleash-client-go/v3":  "unleash",
	"github.com/Unleash/unleash-client-go/v4":  "unleash",
	"github.com/nats-io/nats.go":               "nats",
}

var versionElem = regexp.MustCompile(`^v[0-9]+$`)
var dotVersion = regexp.MustCompile(`\.v[0-9]+$`)

func guessPkgName(p string) string {
	if n, ok := knownPkgNames[p]; ok {
		return n
	}
	parts := strings.Split(p, "/")
	last := parts[len(parts)-1]
	if versionElem.MatchString(last) && len(parts) > 1 {
		last = parts[len(parts)-2]
	}
	last = dotVersion.ReplaceAllString(last, "")
	last = strings.TrimSuffix(last, ".go")
	last = strings.TrimPrefix(last, "go-")
	last = strings.TrimSuffix(last, "-go")
	last = strings.ReplaceAll(last, "-", "")
	return last
}

func (fc *fileCtx) run() {
	fc.importFacts()
	fc.entrypoint()
	var stack []ast.Node
	ast.Inspect(fc.file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			fc.call(x, stack)
		case *ast.CompositeLit:
			fc.composite(x)
		case *ast.SelectorExpr:
			fc.selector(x, stack)
		case *ast.StructType:
			fc.structTags(x)
		}
		stack = append(stack, n)
		return true
	})
}

func (fc *fileCtx) call(c *ast.CallExpr, stack []ast.Node) {
	fc.callTable(c)
	fc.configCall(c, stack)
	fc.metricCall(c)
	fc.routeCall(c, stack)
	fc.telemetryCall(c)
}

// pos returns the location of a node.
func (fc *fileCtx) pos(n ast.Node) inventory.Location {
	p := fc.fset.Position(n.Pos())
	return inventory.Location{File: fc.src.Path, Line: p.Line}
}

// sqlDrivers maps database/sql driver names to the store behind them.
var sqlDrivers = map[string]string{
	"postgres": "postgres", "pgx": "postgres", "cloudsqlpostgres": "postgres",
	"mysql": "mysql", "sqlite3": "sqlite", "sqlite": "sqlite",
	"sqlserver": "sql", "mssql": "sql", "clickhouse": "clickhouse", "snowflake": "snowflake",
}

func (fc *fileCtx) add(k inventory.Kind, cat, name, detail string, n ast.Node, conf inventory.Confidence, attrs map[string]string) {
	if k == inventory.KindDependency && cat == "sql" {
		if c, ok := sqlDrivers[name]; ok {
			cat = c
		}
	}
	fc.res.Facts = append(fc.res.Facts, inventory.Fact{
		Kind:       k,
		Category:   cat,
		Name:       name,
		Detail:     detail,
		Attrs:      attrs,
		Location:   fc.pos(n),
		Package:    fc.src.Package,
		Confidence: conf,
		Extractor:  "go",
	})
}

func (fc *fileCtx) gap(rule string, sev inventory.Severity, msg string, n ast.Node) {
	loc := fc.pos(n)
	fc.res.Gaps = append(fc.res.Gaps, inventory.Gap{
		Rule:     rule,
		Severity: sev,
		Message:  msg,
		Location: &loc,
		Package:  fc.src.Package,
	})
}

// pkgRef resolves X.Sel where X is an imported package. It returns the import
// path and the selected name.
func (fc *fileCtx) pkgRef(e ast.Expr) (string, string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Obj != nil {
		return "", "", false
	}
	p, ok := fc.imports[id.Name]
	if !ok {
		return "", "", false
	}
	return p, sel.Sel.Name, true
}

// hasImportPrefix reports whether any import path starts with prefix.
func (fc *fileCtx) hasImportPrefix(prefixes ...string) bool {
	for p := range fc.paths {
		for _, pre := range prefixes {
			if p == pre || strings.HasPrefix(p, pre+"/") {
				return true
			}
		}
	}
	return false
}

func stringLit(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(bl.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// strValue returns a string literal or a resolved file-level constant.
func (fc *fileCtx) strValue(e ast.Expr) (string, bool) {
	if s, ok := stringLit(e); ok {
		return s, true
	}
	if id, ok := e.(*ast.Ident); ok {
		if v, ok := fc.consts[id.Name]; ok {
			return v, true
		}
	}
	return "", false
}

// text prints an expression back as Go source, on one line, trimmed.
func (fc *fileCtx) text(e ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fc.fset, e); err != nil {
		return fmt.Sprintf("%T", e)
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if len(s) > 100 {
		s = s[:97] + "..."
	}
	return s
}

// valueOrText returns the string value of e if it is a literal or known
// constant, otherwise the expression text in braces.
func (fc *fileCtx) valueOrText(e ast.Expr) string {
	if s, ok := fc.strValue(e); ok {
		return s
	}
	return "{" + fc.text(e) + "}"
}

// concatText renders a + b + c string concatenation, keeping literal parts
// and showing other parts as {expr}. Useful for routes like prefix+"/healthz".
func (fc *fileCtx) concatText(e ast.Expr) string {
	if be, ok := e.(*ast.BinaryExpr); ok && be.Op == token.ADD {
		return fc.concatText(be.X) + fc.concatText(be.Y)
	}
	if c, ok := e.(*ast.CallExpr); ok {
		if p, fn, ok := fc.pkgRef(c.Fun); ok && (p == "path" || p == "path/filepath") && fn == "Join" {
			var parts []string
			for _, a := range c.Args {
				parts = append(parts, strings.Trim(fc.concatText(a), "/"))
			}
			return "/" + path.Join(parts...)
		}
	}
	return fc.valueOrText(e)
}

// fields returns the key/value pairs of a keyed composite literal.
func fields(cl *ast.CompositeLit) map[string]ast.Expr {
	m := map[string]ast.Expr{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if k, ok := kv.Key.(*ast.Ident); ok {
			m[k.Name] = kv.Value
		}
	}
	return m
}

// compositeOf unwraps &T{...} and T{...}.
func compositeOf(e ast.Expr) (*ast.CompositeLit, bool) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	return cl, ok
}

// chain returns the calls wrapped around c in a method chain, innermost
// first, e.g. for kingpin.Flag(...).Default("x").String() called on the Flag
// call it returns the Default and String calls.
func chain(c *ast.CallExpr, stack []ast.Node) []*ast.CallExpr {
	var out []*ast.CallExpr
	cur := ast.Node(c)
	for i := len(stack) - 1; i >= 1; i -= 2 {
		sel, ok := stack[i].(*ast.SelectorExpr)
		if !ok || sel.X != cur {
			break
		}
		call, ok := stack[i-1].(*ast.CallExpr)
		if !ok || call.Fun != sel {
			break
		}
		out = append(out, call)
		cur = call
	}
	return out
}

func methodName(c *ast.CallExpr) string {
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return ""
}

func (fc *fileCtx) entrypoint() {
	if fc.file.Name.Name != "main" {
		return
	}
	for _, d := range fc.file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "main" {
			fc.add(inventory.KindEntrypoint, "main", fc.src.Package, "func main", fd, inventory.Declared, nil)
		}
	}
}

// stubs filled in by the other files in this package.

// Patterns lists the files the Go extractor reads.
func (e *Extractor) Patterns() []string { return []string{"*.go"} }

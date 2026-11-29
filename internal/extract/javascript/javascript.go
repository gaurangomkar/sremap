// Package javascript reads TypeScript and JavaScript with the tree-sitter
// grammars. Both languages share one adapter and one rule table.
package javascript

import (
	"regexp"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	jsgrammar "github.com/odvcencio/gotreesitter/grammars/javascript"
	tsxgrammar "github.com/odvcencio/gotreesitter/grammars/tsx"
	tsgrammar "github.com/odvcencio/gotreesitter/grammars/typescript"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var envBases = []string{"process.env", "import.meta.env", "Bun.env"}

// TypeScript is the TypeScript language definition.
var TypeScript = &syntax.Language{
	ID:   "typescript",
	Name: "TypeScript",
	Exts: []string{".ts", ".tsx", ".mts", ".cts"},
	Grammar: func(p string) *ts.Language {
		if strings.HasSuffix(p, ".tsx") {
			return tsxgrammar.Language()
		}
		return tsgrammar.Language()
	},
	IsTest:   isTest,
	Ignore:   ignore,
	Adapter:  adapter{},
	Libs:     libs,
	Rules:    rules,
	EnvBases: envBases,
	Hooks:    hooks,
}

// JavaScript is the JavaScript language definition. The JS grammar also
// handles JSX.
var JavaScript = &syntax.Language{
	ID:       "javascript",
	Name:     "JavaScript",
	Exts:     []string{".js", ".jsx", ".mjs", ".cjs"},
	Grammar:  func(string) *ts.Language { return jsgrammar.Language() },
	IsTest:   isTest,
	Ignore:   ignore,
	Adapter:  adapter{},
	Libs:     libs,
	Rules:    rules,
	EnvBases: envBases,
	Hooks:    hooks,
}

// NewTypeScript returns the TypeScript extractor.
func NewTypeScript() *syntax.Extractor { return syntax.New(TypeScript) }

// NewJavaScript returns the JavaScript extractor.
func NewJavaScript() *syntax.Extractor { return syntax.New(JavaScript) }

var testRe = regexp.MustCompile(`\.(test|spec|e2e-spec|stories|cy)\.[cm]?[jt]sx?$`)

func isTest(p string) bool {
	if testRe.MatchString(p) {
		return true
	}
	for _, d := range []string{"__tests__", "__mocks__", "test", "tests", "e2e", "cypress", "playwright"} {
		if strings.HasPrefix(p, d+"/") || strings.Contains(p, "/"+d+"/") {
			return true
		}
	}
	return false
}

func ignore(p string) bool {
	if strings.HasSuffix(p, ".d.ts") || strings.HasSuffix(p, ".d.mts") || strings.HasSuffix(p, ".d.cts") ||
		strings.Contains(p, ".min.") || strings.Contains(p, ".bundle.") {
		return true
	}
	for _, d := range []string{"build", "coverage", "public", "static", "out", "storybook-static"} {
		if strings.HasPrefix(p, d+"/") || strings.Contains(p, "/"+d+"/") {
			return true
		}
	}
	return false
}

type adapter struct{}

func (adapter) Skip(*syntax.File, *ts.Node) bool { return false }

func (a adapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "import_statement":
		a.importStmt(f, n)
	case "call_expression":
		fn := f.Field(n, "function")
		if f.Type(fn) == "identifier" && f.Text(fn) == "require" {
			a.require(f, n)
			return
		}
		if f.Type(fn) == "import" {
			return
		}
		f.AddCall(a.call(f, n))
	case "new_expression":
		f.AddCall(a.call(f, n))
	case "decorator":
		// @Injectable without parentheses
		if ch := f.Named(n); len(ch) == 1 && f.Type(ch[0]) != "call_expression" {
			if name, ok := dotted(f, ch[0]); ok {
				f.AddCall(&syntax.Call{Callee: f.Canonical(name), Annotation: true, Node: ch[0]})
			}
		}
	case "member_expression":
		obj := f.Field(n, "object")
		if base := f.Text(obj); isEnvBase(base) {
			if p := f.Parent(); p != nil && f.Type(p) == "call_expression" && f.Field(p, "function") == n {
				return
			}
			f.AddAccess(base, f.Text(f.Field(n, "property")), n, a.fallback(f, n))
		}
	case "subscript_expression":
		obj := f.Field(n, "object")
		if base := f.Text(obj); isEnvBase(base) {
			if key, ok := f.String(a.Value(f, f.Field(n, "index"))); ok {
				f.AddAccess(base, key, n, a.fallback(f, n))
			}
		}
	case "variable_declarator":
		a.declarator(f, n)
	case "assignment_expression":
		left := f.Field(n, "left")
		if f.Type(left) == "member_expression" {
			f.AddAssign(f.Text(left), a.Value(f, f.Field(n, "right")), n)
		}
	case "export_statement":
		nextRoute(f, n)
	}
}

// fallback returns the default in process.env.X ?? "d" or || "d", looking
// through a cast or Number(...) wrapper.
func (a adapter) fallback(f *syntax.File, n *ts.Node) string {
	cur := n
	for i := len(f.Stack) - 1; i >= 0; i-- {
		p := f.Stack[i]
		switch f.Type(p) {
		case "as_expression", "non_null_expression", "parenthesized_expression":
			cur = p
			continue
		case "binary_expression":
			op := f.Field(p, "operator")
			left := f.Field(p, "left")
			if op != nil && (f.Text(op) == "??" || f.Text(op) == "||") && left != nil && left.StartByte() == cur.StartByte() && left.EndByte() == cur.EndByte() {
				return f.Plain(a.Value(f, f.Field(p, "right")))
			}
		}
		return ""
	}
	return ""
}

func isEnvBase(s string) bool {
	for _, b := range envBases {
		if s == b {
			return true
		}
	}
	return false
}

func unquote(s string) string { return strings.Trim(s, "'\"`") }

func (a adapter) importStmt(f *syntax.File, n *ts.Node) {
	src := f.Field(n, "source")
	if src == nil {
		return
	}
	mod := unquote(f.Text(src))
	if strings.HasPrefix(mod, ".") {
		return
	}
	f.AddImport(mod, n)
	clause := f.FirstOfType(n, "import_clause")
	if clause == nil {
		return
	}
	for _, ch := range f.Named(clause) {
		switch f.Type(ch) {
		case "identifier":
			f.Alias(f.Text(ch), mod)
		case "namespace_import":
			if id := f.FirstOfType(ch, "identifier"); id != nil {
				f.Alias(f.Text(id), mod)
			}
		case "named_imports":
			for _, sp := range f.Named(ch) {
				if f.Type(sp) != "import_specifier" {
					continue
				}
				name := f.Text(f.Field(sp, "name"))
				local := name
				if al := f.Field(sp, "alias"); al != nil {
					local = f.Text(al)
				}
				f.Alias(local, mod+"."+name)
			}
		}
	}
}

// require handles const x = require('m') and const { a, b: c } = require('m').
func (a adapter) require(f *syntax.File, n *ts.Node) {
	args := f.Named(f.Field(n, "arguments"))
	if len(args) != 1 || f.Type(args[0]) != "string" {
		return
	}
	mod := unquote(f.Text(args[0]))
	if strings.HasPrefix(mod, ".") {
		return
	}
	f.AddImport(mod, n)
	p := f.Parent()
	if p == nil || f.Type(p) != "variable_declarator" {
		return
	}
	name := f.Field(p, "name")
	switch f.Type(name) {
	case "identifier":
		f.Alias(f.Text(name), mod)
	case "object_pattern":
		for _, ch := range f.Named(name) {
			switch f.Type(ch) {
			case "shorthand_property_identifier_pattern":
				f.Alias(f.Text(ch), mod+"."+f.Text(ch))
			case "pair_pattern":
				f.Alias(f.Text(f.Field(ch, "value")), mod+"."+f.Text(f.Field(ch, "key")))
			}
		}
	}
}

func requiredModule(f *syntax.File, n *ts.Node) string {
	if n == nil || f.Type(n) != "call_expression" {
		return ""
	}
	fn := f.Field(n, "function")
	if f.Type(fn) != "identifier" || f.Text(fn) != "require" {
		return ""
	}
	args := f.Named(f.Field(n, "arguments"))
	if len(args) != 1 || f.Type(args[0]) != "string" {
		return ""
	}
	return unquote(f.Text(args[0]))
}

// declarator records module constants and destructured process.env reads.
func (a adapter) declarator(f *syntax.File, n *ts.Node) {
	name, val := f.Field(n, "name"), f.Field(n, "value")
	if name == nil || val == nil {
		return
	}
	switch f.Type(name) {
	case "identifier":
		if topLevel(f) {
			v := a.Value(f, val)
			v.Node = val
			f.Consts[f.Text(name)] = v
		}
	case "object_pattern":
		base := f.Text(unwrap(f, val))
		if !isEnvBase(base) {
			return
		}
		for _, ch := range f.Named(name) {
			attrs := map[string]string{}
			var key string
			switch f.Type(ch) {
			case "shorthand_property_identifier_pattern":
				key = f.Text(ch)
			case "object_assignment_pattern":
				key = f.Text(f.Field(ch, "left"))
				attrs["default"] = f.Plain(a.Value(f, f.Field(ch, "right")))
			case "pair_pattern":
				key = f.Text(f.Field(ch, "key"))
				if v := f.Field(ch, "value"); v != nil && f.Type(v) == "assignment_pattern" {
					attrs["default"] = f.Plain(a.Value(f, f.Field(v, "right")))
				}
			}
			if key != "" {
				f.Fact(inventory.KindConfig, "env", key, base, f.Line(ch), inventory.Declared, attrs)
			}
		}
	}
}

// topLevel reports whether the declaration being visited is at module scope.
func topLevel(f *syntax.File) bool {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		switch f.Type(f.Stack[i]) {
		case "program":
			return true
		case "lexical_declaration", "variable_declaration", "export_statement":
			continue
		default:
			return false
		}
	}
	return false
}

func unwrap(f *syntax.File, n *ts.Node) *ts.Node {
	for n != nil {
		switch f.Type(n) {
		case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "await_expression", "type_assertion":
			ch := f.Named(n)
			if len(ch) == 0 {
				return n
			}
			n = ch[0]
		default:
			return n
		}
	}
	return n
}

func dotted(f *syntax.File, n *ts.Node) (string, bool) {
	n = unwrap(f, n)
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "identifier", "this", "super", "property_identifier":
		return f.Text(n), true
	case "member_expression":
		obj, ok := dotted(f, f.Field(n, "object"))
		if !ok {
			return "", false
		}
		return obj + "." + f.Text(f.Field(n, "property")), true
	}
	return "", false
}

func (a adapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	isNew := f.Type(n) == "new_expression"
	fn := f.Field(n, "function")
	if isNew {
		fn = f.Field(n, "constructor")
	}
	c := &syntax.Call{Node: n, New: isNew}
	if p := f.Parent(); p != nil && f.Type(p) == "decorator" {
		c.Annotation = true
		c.Prefix = controllerPrefix(f, a)
	}
	if name, ok := dotted(f, fn); ok {
		c.Callee = f.Canonical(name)
	} else if mod := requiredModule(f, fn); mod != "" {
		// require('fastify')({ logger: true })
		c.Callee = mod
	} else if m := unwrap(f, fn); m != nil && f.Type(m) == "member_expression" {
		c.Method = f.Text(f.Field(m, "property"))
		c.Callee = "?." + c.Method
		c.Recv = f.Field(m, "object")
	} else {
		return nil
	}
	if m := unwrap(f, fn); m != nil && f.Type(m) == "member_expression" {
		// in a chain spread over lines, cite the line of .method(
		c.Line = f.Line(f.Field(m, "property"))
	}
	c.Args = a.args(f, f.Field(n, "arguments"))
	return c
}

func (a adapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	for _, ch := range f.Named(n) {
		if f.Type(ch) == "spread_element" {
			continue
		}
		out = append(out, syntax.Arg{Val: a.Value(f, ch)})
	}
	return out
}

// controllerPrefix returns the path from a NestJS @Controller('x') on the
// class that encloses the decorator being visited.
func controllerPrefix(f *syntax.File, a adapter) string {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		cls := f.Stack[i]
		t := f.Type(cls)
		if t != "class_declaration" && t != "class" && t != "abstract_class_declaration" {
			continue
		}
		decs := []*ts.Node{}
		for _, ch := range f.Named(cls) {
			if f.Type(ch) == "decorator" {
				decs = append(decs, ch)
			}
		}
		// decorators before "export class" hang off the export statement
		if i > 0 && f.Type(f.Stack[i-1]) == "export_statement" {
			for _, ch := range f.Named(f.Stack[i-1]) {
				if f.Type(ch) == "decorator" {
					decs = append(decs, ch)
				}
			}
		}
		for _, d := range decs {
			call := f.FirstOfType(d, "call_expression")
			if call == nil {
				continue
			}
			name, _ := dotted(f, f.Field(call, "function"))
			if name != "Controller" {
				continue
			}
			args := a.args(f, f.Field(call, "arguments"))
			if len(args) == 0 {
				return "/"
			}
			v := args[0].Val
			if v.Kind == syntax.Map {
				for _, p := range v.Pairs {
					if p.Key == "path" {
						v = p.Val
					}
				}
			}
			if s, ok := f.String(v); ok {
				return "/" + strings.TrimPrefix(s, "/")
			}
			return "/"
		}
		return ""
	}
	return ""
}

func (a adapter) Value(f *syntax.File, n *ts.Node) syntax.Value {
	v := syntax.Value{Node: n, Text: syntax.Short(f.Text(n))}
	if n == nil {
		return v
	}
	switch f.Type(n) {
	case "string":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			b.WriteString(f.Text(ch))
		}
		v.Str = b.String()
	case "template_string":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "template_substitution":
				b.WriteString("{" + strings.TrimSuffix(strings.TrimPrefix(f.Text(ch), "${"), "}") + "}")
				v.Dynamic = true
			default:
				b.WriteString(f.Text(ch))
			}
		}
		v.Str = b.String()
	case "number":
		v.Kind, v.Str = syntax.Num, strings.ReplaceAll(f.Text(n), "_", "")
	case "true", "false":
		v.Kind, v.Str = syntax.Bool, f.Text(n)
	case "null", "undefined":
		v.Kind = syntax.Null
	case "identifier":
		if f.Text(n) == "undefined" {
			v.Kind = syntax.Null
		} else {
			v.Kind, v.Str = syntax.Ident, f.Text(n)
		}
	case "object":
		v.Kind = syntax.Map
		for _, p := range f.Named(n) {
			switch f.Type(p) {
			case "pair":
				k := f.Field(p, "key")
				key := f.Text(k)
				switch f.Type(k) {
				case "string":
					key = unquote(key)
				case "computed_property_name":
					if ch := f.Named(k); len(ch) == 1 {
						if s, ok := f.String(a.Value(f, ch[0])); ok {
							key = s
						}
					}
				}
				v.Pairs = append(v.Pairs, syntax.Arg{Key: key, Val: a.Value(f, f.Field(p, "value"))})
			case "shorthand_property_identifier":
				v.Pairs = append(v.Pairs, syntax.Arg{Key: f.Text(p), Val: syntax.Value{Kind: syntax.Ident, Str: f.Text(p), Text: f.Text(p), Node: p}})
			}
		}
	case "array":
		v.Kind = syntax.List
		for _, ch := range f.Named(n) {
			v.Items = append(v.Items, a.Value(f, ch))
		}
	case "arrow_function", "function_expression", "function", "generator_function":
		v.Kind = syntax.Func
	case "call_expression", "new_expression":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
	case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "await_expression", "type_assertion":
		if u := unwrap(f, n); u != n {
			return a.Value(f, u)
		}
	case "binary_expression":
		l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
		op := f.Field(n, "operator")
		if op != nil && f.Text(op) == "+" {
			ls, lok := f.String(l)
			rs, rok := f.String(r)
			if lok || rok {
				if !lok {
					ls, v.Dynamic = "{"+l.Text+"}", true
				}
				if !rok {
					rs, v.Dynamic = "{"+r.Text+"}", true
				}
				v.Kind, v.Str = syntax.Str, ls+rs
			}
		}
	}
	return v
}

var nextVerbs = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true}

var (
	appRouteRe = regexp.MustCompile(`(?:^|/)app/(.*?)/?route\.[cm]?[jt]sx?$`)
	pagesAPIRe = regexp.MustCompile(`(?:^|/)pages/(api/.*?)(?:/index)?\.[cm]?[jt]sx?$`)
	groupRe    = regexp.MustCompile(`\([^/]*\)/?`)
)

// nextRoute reports Next.js route handlers: export function GET in
// app/**/route.ts, and the default export of pages/api/**.
func nextRoute(f *syntax.File, n *ts.Node) {
	if m := appRouteRe.FindStringSubmatch(f.Path); m != nil {
		var names []*ts.Node
		if d := f.Field(n, "declaration"); d != nil {
			switch f.Type(d) {
			case "function_declaration":
				names = append(names, f.Field(d, "name"))
			case "lexical_declaration":
				for _, vd := range f.Named(d) {
					if f.Type(vd) == "variable_declarator" {
						names = append(names, f.Field(vd, "name"))
					}
				}
			}
		}
		for _, nm := range names {
			verb := f.Text(nm)
			if !nextVerbs[verb] {
				continue
			}
			p := "/" + strings.TrimSuffix(groupRe.ReplaceAllString(m[1], ""), "/")
			full := syntax.JoinPath("", p)
			f.Fact(inventory.KindEndpoint, "http", full, verb+" "+full, f.Line(n), inventory.Declared,
				map[string]string{"method": verb, "role": extract.RouteRole(full), "register": "next.js app router"})
		}
		return
	}
	if m := pagesAPIRe.FindStringSubmatch(f.Path); m != nil && strings.HasPrefix(strings.TrimSpace(f.Text(n)), "export default") {
		full := "/" + m[1]
		f.Fact(inventory.KindEndpoint, "http", full, full, f.Line(n), inventory.Declared,
			map[string]string{"role": extract.RouteRole(full), "register": "next.js pages/api"})
	}
}

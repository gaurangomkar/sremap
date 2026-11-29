// Package csharp reads C# services with the tree-sitter C# grammar.
package csharp

import (
	"regexp"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/c_sharp"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Language is the C# language definition.
var Language = &syntax.Language{
	ID:      "csharp",
	Name:    "C#",
	Exts:    []string{".cs"},
	Grammar: func(string) *ts.Language { return grammar.Language() },
	IsTest:  isTest,
	Ignore:  ignore,
	Adapter: adapter{},
	Libs:    libs,
	Rules:   rules,
	Hooks:   hooks,
}

// New returns the C# extractor.
func New() *syntax.Extractor { return syntax.New(Language) }

var testRe = regexp.MustCompile(`(Tests?|Specs?)\.cs$`)

func isTest(p string) bool {
	if testRe.MatchString(p) {
		return true
	}
	for _, part := range strings.Split(p, "/") {
		if strings.HasSuffix(part, ".Tests") || strings.HasSuffix(part, ".Test") || strings.HasSuffix(part, ".IntegrationTests") || part == "tests" || part == "test" {
			return true
		}
	}
	return false
}

func ignore(p string) bool {
	return strings.HasSuffix(p, ".g.cs") || strings.HasSuffix(p, ".Designer.cs") || strings.HasSuffix(p, ".AssemblyInfo.cs") ||
		strings.Contains(p, "/obj/") || strings.Contains(p, "/bin/") || strings.Contains(p, "/Migrations/")
}

const tlsMsg = "Certificate validation is switched off here, so the connection can be intercepted. Fine in a test, risky anywhere else."

var httpAttrs = map[string]bool{"HttpGet": true, "HttpPost": true, "HttpPut": true, "HttpDelete": true, "HttpPatch": true, "HttpHead": true, "HttpOptions": true}

type adapter struct{}

func (adapter) Skip(*syntax.File, *ts.Node) bool { return false }

func (a adapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "using_directive":
		a.using(f, n)
	case "invocation_expression", "object_creation_expression":
		c := a.call(f, n)
		f.AddCall(c)
		if c != nil && strings.HasSuffix(c.Callee, "GetEnvironmentVariable") {
			a.envDefault(f, c)
		}
	case "binary_expression":
		// The grammar reads F<T>("x") in some positions as (F < T) > ("x").
		if c := a.genericCall(f, n); c != nil {
			f.AddCall(c)
		}
	case "attribute":
		a.attribute(f, n)
	case "assignment_expression":
		left := f.Field(n, "left")
		var m string
		val := a.Value(f, f.Field(n, "right"))
		switch f.Type(left) {
		case "member_access_expression":
			f.AddAssign(f.Text(left), val, n)
			m = f.Text(f.Field(left, "name"))
		case "identifier":
			m = f.Text(left)
		default:
			return
		}
		if (m == "ServerCertificateCustomValidationCallback" || m == "RemoteCertificateValidationCallback") && val.Kind == syntax.Func &&
			strings.HasSuffix(strings.TrimSpace(f.Text(f.Field(n, "right"))), "true") {
			f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, f.Line(n))
		}
	case "identifier":
		if f.Text(n) == "DangerousAcceptAnyServerCertificateValidator" {
			f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, f.Line(n))
		}
	case "field_declaration":
		t := f.Text(n)
		if !strings.Contains(t, "const ") && (!strings.Contains(t, "static ") || !strings.Contains(t, "readonly ")) {
			return
		}
		a.declare(f, n)
	case "local_declaration_statement":
		if strings.HasPrefix(strings.TrimSpace(f.Text(n)), "const ") {
			a.declare(f, n)
		}
	case "element_access_expression":
		// configuration["Section:Key"]
		obj := f.Text(f.Field(n, "expression"))
		if lo := strings.ToLower(obj); !strings.Contains(lo, "config") && !strings.HasSuffix(lo, "cfg") {
			return
		}
		args := f.FirstOfType(n, "bracketed_argument_list")
		if args == nil {
			return
		}
		ch := f.Named(args)
		if len(ch) != 1 {
			return
		}
		if key, ok := f.String(a.Value(f, unarg(f, ch[0]))); ok {
			f.Fact(inventory.KindConfig, "config-key", key, obj+"[...]", f.Line(n), inventory.Declared, nil)
		}
	case "method_declaration":
		if before, _, ok := strings.Cut(f.Text(n), "Main"); ok && f.Text(f.Field(n, "name")) == "Main" && strings.Contains(before, "static") {
			f.Fact(inventory.KindEntrypoint, "main", f.Path, "static Main", f.Line(n), inventory.Declared, nil)
		}
	case "global_statement":
		if p := f.Parent(); p != nil {
			for _, ch := range f.Named(p) {
				if f.Type(ch) == "global_statement" {
					if ch.StartByte() == n.StartByte() {
						f.Fact(inventory.KindEntrypoint, "main", f.Path, "top-level statements", f.Line(n), inventory.Declared, nil)
					}
					break
				}
			}
		}
	}
}

func (a adapter) using(f *syntax.File, n *ts.Node) {
	var name, alias *ts.Node
	for _, ch := range f.Named(n) {
		switch f.Type(ch) {
		case "qualified_name", "identifier":
			if name == nil {
				name = ch
			} else {
				alias, name = name, ch
			}
		case "name_equals":
			alias = f.FirstOfType(ch, "identifier")
		}
	}
	if name == nil {
		return
	}
	p := strings.ReplaceAll(f.Text(name), " ", "")
	f.AddImport(p, n)
	if alias != nil && alias != name {
		f.Alias(f.Text(alias), p)
	}
}

func (a adapter) declare(f *syntax.File, n *ts.Node) {
	vd := f.FirstOfType(n, "variable_declaration")
	if vd == nil {
		return
	}
	for _, d := range f.Named(vd) {
		if f.Type(d) != "variable_declarator" {
			continue
		}
		ch := f.Named(d)
		if len(ch) < 2 {
			continue
		}
		v := a.Value(f, ch[len(ch)-1])
		v.Node = ch[len(ch)-1]
		f.Consts[f.Text(ch[0])] = v
	}
}

// envDefault reports Environment.GetEnvironmentVariable("X") ?? "d".
func (a adapter) envDefault(f *syntax.File, c *syntax.Call) {
	p := c.Positional()
	if len(p) == 0 {
		return
	}
	name, ok := f.String(p[0])
	if !ok || len(f.Stack) == 0 {
		return
	}
	be := f.Stack[len(f.Stack)-1]
	if f.Type(be) != "binary_expression" || !strings.Contains(f.Text(be), "??") {
		return
	}
	if l := f.Field(be, "left"); l == nil || l.StartByte() != c.Node.StartByte() {
		return
	}
	f.Fact(inventory.KindConfig, "env", name, c.Callee, c.Line, inventory.Declared,
		map[string]string{"call": c.Callee, "default": f.Plain(a.Value(f, f.Field(be, "right")))})
}

func simpleName(f *syntax.File, n *ts.Node) string {
	if n == nil {
		return ""
	}
	if f.Type(n) == "generic_name" {
		if id := f.FirstOfType(n, "identifier"); id != nil {
			return f.Text(id)
		}
	}
	return f.Text(n)
}

func dotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "identifier", "this", "this_expression", "predefined_type":
		return f.Text(n), true
	case "generic_name":
		return simpleName(f, n), true
	case "qualified_name":
		q, ok := dotted(f, f.Field(n, "qualifier"))
		if !ok {
			return "", false
		}
		return q + "." + simpleName(f, f.Field(n, "name")), true
	case "member_access_expression":
		obj, ok := dotted(f, f.Field(n, "expression"))
		if !ok {
			return "", false
		}
		return obj + "." + simpleName(f, f.Field(n, "name")), true
	}
	return "", false
}

func (a adapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	c := &syntax.Call{Node: n}
	if f.Type(n) == "object_creation_expression" {
		c.New = true
		name, ok := dotted(f, f.Field(n, "type"))
		if !ok {
			return nil
		}
		c.Callee = f.Canonical(name)
		c.Args = a.args(f, f.Field(n, "arguments"))
		if init := f.Field(n, "initializer"); init != nil {
			c.Args = append(c.Args, a.initializer(f, init)...)
		}
		return c
	}
	fn := f.Field(n, "function")
	if name, ok := dotted(f, fn); ok {
		c.Callee = f.Canonical(name)
	} else if f.Type(fn) == "member_access_expression" {
		c.Method = simpleName(f, f.Field(fn, "name"))
		c.Callee = "?." + c.Method
		c.Recv = f.Field(fn, "expression")
	} else {
		return nil
	}
	if f.Type(fn) == "member_access_expression" {
		c.Line = f.Line(f.Field(fn, "name"))
	}
	c.Args = a.args(f, f.Field(n, "arguments"))
	// AddHttpClient<CarrierClient>(): keep the type argument as TypeArg.
	g := fn
	if f.Type(fn) == "member_access_expression" {
		g = f.Field(fn, "name")
	}
	if f.Type(g) == "generic_name" {
		if tl := f.FirstOfType(g, "type_argument_list"); tl != nil {
			if ts := f.Named(tl); len(ts) > 0 {
				c.Args = append(c.Args, syntax.Arg{Key: "TypeArg", Val: syntax.Value{Kind: syntax.Str, Str: f.Text(ts[len(ts)-1]), Text: f.Text(ts[len(ts)-1])}})
			}
		}
	}
	return c
}

// genericCall rebuilds a call the parser split into comparisons:
// binary(binary(callee, "<", T), ">", parenthesized(arg)).
func (a adapter) genericCall(f *syntax.File, n *ts.Node) *syntax.Call {
	l, r := f.Field(n, "left"), f.Field(n, "right")
	if f.Type(l) != "binary_expression" || f.Type(r) != "parenthesized_expression" {
		return nil
	}
	t := f.Text(n)
	if !strings.Contains(t, "<") || !strings.Contains(t, ">") {
		return nil
	}
	fn := f.Field(l, "left")
	name, ok := dotted(f, fn)
	if !ok || !strings.HasPrefix(strings.TrimSpace(t[len(f.Text(fn)):]), "<") {
		return nil
	}
	c := &syntax.Call{Node: n, Callee: f.Canonical(name), Line: f.Line(n)}
	for _, ch := range f.Named(r) {
		c.Args = append(c.Args, syntax.Arg{Val: a.Value(f, ch)})
	}
	return c
}

func unarg(f *syntax.File, n *ts.Node) *ts.Node {
	if f.Type(n) == "argument" || f.Type(n) == "attribute_argument" {
		ch := f.Named(n)
		if len(ch) > 0 {
			return ch[len(ch)-1]
		}
	}
	return n
}

func (a adapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	for _, arg := range f.Named(n) {
		t := f.Type(arg)
		if t != "argument" && t != "attribute_argument" {
			continue
		}
		key := ""
		if nm := f.Field(arg, "name"); nm != nil {
			key = f.Text(nm)
		} else if nc := f.FirstOfType(arg, "name_colon", "name_equals"); nc != nil {
			if id := f.FirstOfType(nc, "identifier"); id != nil {
				key = f.Text(id)
			}
		}
		out = append(out, syntax.Arg{Key: key, Val: a.Value(f, unarg(f, arg))})
	}
	return out
}

// initializer turns { A = 1, B = "x" } into named arguments.
func (a adapter) initializer(f *syntax.File, n *ts.Node) []syntax.Arg {
	var out []syntax.Arg
	for _, as := range f.Named(n) {
		if f.Type(as) != "assignment_expression" {
			continue
		}
		left := f.Field(as, "left")
		if f.Type(left) != "identifier" {
			continue
		}
		out = append(out, syntax.Arg{Key: f.Text(left), Val: a.Value(f, f.Field(as, "right"))})
	}
	return out
}

func (a adapter) attribute(f *syntax.File, n *ts.Node) {
	name := simpleName(f, f.Field(n, "name"))
	name = strings.TrimSuffix(name, "Attribute")
	target := a.target(f)
	if target == "class" && name == "Route" {
		return // read by classPrefix
	}
	c := &syntax.Call{Callee: f.Canonical(name), Annotation: true, Node: n}
	c.Args = a.args(f, f.FirstOfType(n, "attribute_argument_list"))
	if target == "method" {
		c.Prefix = a.classPrefix(f)
		sib := a.siblings(f)
		if httpAttrs[name] && len(c.Positional()) == 0 {
			if r, ok := sib["Route"]; ok {
				c.Args = r
			}
		}
		if name == "Route" {
			for h := range httpAttrs {
				if _, ok := sib[h]; ok {
					return // the Http* attribute reports it
				}
			}
		}
	}
	f.AddCall(c)
}

// target is "class", "method" or "" for the declaration the attribute
// being visited belongs to.
func (a adapter) target(f *syntax.File) string {
	if len(f.Stack) < 2 || f.Type(f.Stack[len(f.Stack)-1]) != "attribute_list" {
		return ""
	}
	switch f.Type(f.Stack[len(f.Stack)-2]) {
	case "class_declaration", "record_declaration", "interface_declaration", "struct_declaration":
		return "class"
	case "method_declaration", "local_function_statement":
		return "method"
	}
	return ""
}

// siblings returns the other attributes on the same method, by name.
func (a adapter) siblings(f *syntax.File) map[string][]syntax.Arg {
	out := map[string][]syntax.Arg{}
	decl := f.Stack[len(f.Stack)-2]
	for _, al := range f.Named(decl) {
		if f.Type(al) != "attribute_list" {
			continue
		}
		for _, at := range f.Named(al) {
			if f.Type(at) == "attribute" {
				nm := strings.TrimSuffix(simpleName(f, f.Field(at, "name")), "Attribute")
				out[nm] = a.args(f, f.FirstOfType(at, "attribute_argument_list"))
			}
		}
	}
	return out
}

// classPrefix returns the class [Route] template with [controller] filled in.
func (a adapter) classPrefix(f *syntax.File) string {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		cls := f.Stack[i]
		if f.Type(cls) != "class_declaration" {
			continue
		}
		ctrl := strings.TrimSuffix(f.Text(f.Field(cls, "name")), "Controller")
		for _, al := range f.Named(cls) {
			if f.Type(al) != "attribute_list" {
				continue
			}
			for _, at := range f.Named(al) {
				if f.Type(at) != "attribute" || strings.TrimSuffix(simpleName(f, f.Field(at, "name")), "Attribute") != "Route" {
					continue
				}
				args := a.args(f, f.FirstOfType(at, "attribute_argument_list"))
				if len(args) == 0 {
					continue
				}
				s, _ := f.Show(args[0].Val)
				s = strings.ReplaceAll(s, "[controller]", ctrl)
				return "/" + strings.TrimPrefix(s, "/")
			}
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
	case "string_literal", "verbatim_string_literal", "raw_string_literal":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			b.WriteString(f.Text(ch))
		}
		if len(f.Named(n)) == 0 {
			b.WriteString(strings.Trim(strings.TrimPrefix(f.Text(n), "@"), `"`))
		}
		v.Str = b.String()
	case "interpolated_string_expression":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "interpolation":
				b.WriteString("{" + strings.Trim(f.Text(ch), "{}") + "}")
				v.Dynamic = true
			default:
				b.WriteString(f.Text(ch))
			}
		}
		v.Str = b.String()
	case "character_literal":
		v.Kind, v.Str = syntax.Str, strings.Trim(f.Text(n), "'")
	case "integer_literal", "real_literal":
		v.Kind, v.Str = syntax.Num, strings.TrimRight(strings.ReplaceAll(f.Text(n), "_", ""), "lLuUfFdDmM")
	case "boolean_literal":
		v.Kind, v.Str = syntax.Bool, f.Text(n)
	case "null_literal":
		v.Kind = syntax.Null
	case "identifier":
		v.Kind, v.Str = syntax.Ident, f.Text(n)
	case "implicit_array_creation_expression", "array_creation_expression", "collection_expression", "initializer_expression":
		v.Kind = syntax.List
		items := f.Named(n)
		if init := f.FirstOfType(n, "initializer_expression"); init != nil && f.Type(n) != "initializer_expression" {
			items = f.Named(init)
		}
		for _, ch := range items {
			if t := f.Type(ch); t == "array_type" || t == "rank_specifier" {
				continue
			}
			v.Items = append(v.Items, a.Value(f, unarg(f, ch)))
		}
	case "object_creation_expression":
		if f.Field(n, "arguments") == nil && f.Field(n, "initializer") != nil {
			v.Kind = syntax.Map
			v.Pairs = a.initializer(f, f.Field(n, "initializer"))
			return v
		}
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
	case "invocation_expression":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
	case "lambda_expression", "anonymous_method_expression":
		v.Kind = syntax.Func
	case "parenthesized_expression", "cast_expression":
		ch := f.Named(n)
		if len(ch) > 0 {
			return a.Value(f, ch[len(ch)-1])
		}
	case "binary_expression":
		if op := f.Field(n, "operator"); op != nil && f.Text(op) == "+" {
			l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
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

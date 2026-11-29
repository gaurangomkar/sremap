package jvm

import (
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	ktgrammar "github.com/odvcencio/gotreesitter/grammars/kotlin"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Kotlin is the Kotlin language definition. Gradle build scripts are left
// to the manifest extractor.
var Kotlin = &syntax.Language{
	ID:      "kotlin",
	Name:    "Kotlin",
	Exts:    []string{".kt", ".kts"},
	Grammar: func(string) *ts.Language { return ktgrammar.Language() },
	IsTest:  isTest,
	Ignore:  ignore,
	Adapter: ktAdapter{},
	Libs:    libs,
	Rules:   rules,
	Hooks:   hooks,
}

// NewKotlin returns the Kotlin extractor.
func NewKotlin() *syntax.Extractor { return syntax.New(Kotlin) }

// The Kotlin grammar has no field names, so children are read by type
// and position.
type ktAdapter struct{}

func (ktAdapter) Skip(*syntax.File, *ts.Node) bool { return false }

func (a ktAdapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "import_header":
		id := f.FirstOfType(n, "identifier")
		if id == nil {
			return
		}
		p := strings.ReplaceAll(f.Text(id), " ", "")
		f.AddImport(p, n)
		if f.FirstOfType(n, "wildcard_import") != nil {
			return
		}
		local := p[strings.LastIndex(p, ".")+1:]
		if al := f.FirstOfType(n, "import_alias"); al != nil {
			if t := f.FirstOfType(al, "type_identifier", "simple_identifier"); t != nil {
				local = f.Text(t)
			}
		}
		f.Alias(local, p)
	case "call_expression":
		c := a.call(f, n)
		f.AddCall(c)
		if c != nil && (c.Callee == "System.getenv" || c.Callee == "java.lang.System.getenv") {
			a.envDefault(f, c)
		}
	case "annotation":
		c := a.annotation(f, n)
		if c != nil {
			f.AddCall(c)
		}
	case "property_declaration":
		ch := f.Named(n)
		var name, val *ts.Node
		for i, x := range ch {
			if f.Type(x) == "variable_declaration" {
				name = f.FirstOfType(x, "simple_identifier")
				if i+1 < len(ch) {
					val = ch[i+1]
				}
			}
		}
		if name != nil && val != nil && ktTopOrObject(f) {
			v := a.Value(f, val)
			v.Node = val
			f.Consts[f.Text(name)] = v
		}
	case "assignment":
		ch := f.Named(n)
		if len(ch) >= 2 {
			f.AddAssign(f.Text(ch[0]), a.Value(f, ch[len(ch)-1]), n)
		}
	case "function_declaration":
		if id := f.FirstOfType(n, "simple_identifier"); id != nil && f.Text(id) == "main" {
			if p := f.Parent(); p != nil && f.Type(p) == "source_file" {
				f.Fact(inventory.KindEntrypoint, "main", f.Path, "fun main", f.Line(n), inventory.Declared, nil)
			}
		}
	case "simple_identifier", "type_identifier":
		if insecureTLS[f.Text(n)] {
			f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, f.Line(n))
		}
	}
}

// envDefault reports System.getenv("X") ?: "d" with its default, looking
// through ?.toInt() and similar conversions.
func (a ktAdapter) envDefault(f *syntax.File, c *syntax.Call) {
	p := c.Positional()
	if len(p) == 0 {
		return
	}
	name, ok := f.String(p[0])
	if !ok {
		return
	}
	for i := len(f.Stack) - 1; i >= 0 && i >= len(f.Stack)-4; i-- {
		if f.Type(f.Stack[i]) != "elvis_expression" {
			continue
		}
		ch := f.Named(f.Stack[i])
		if len(ch) == 2 {
			f.Fact(inventory.KindConfig, "env", name, c.Callee, c.Line, inventory.Declared,
				map[string]string{"call": c.Callee, "default": f.Plain(a.Value(f, ch[1]))})
		}
		return
	}
}

func ktTopOrObject(f *syntax.File) bool {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		switch f.Type(f.Stack[i]) {
		case "source_file", "companion_object", "object_declaration":
			return true
		case "function_declaration", "lambda_literal", "function_body", "class_declaration":
			return false
		}
	}
	return false
}

func ktDotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "simple_identifier", "this_expression", "type_identifier":
		return f.Text(n), true
	case "user_type":
		return strings.ReplaceAll(f.Text(n), " ", ""), true
	case "navigation_expression":
		ch := f.Named(n)
		if len(ch) != 2 {
			return "", false
		}
		obj, ok := ktDotted(f, ch[0])
		if !ok {
			return "", false
		}
		id := f.FirstOfType(ch[1], "simple_identifier")
		if id == nil {
			return "", false
		}
		return obj + "." + f.Text(id), true
	}
	return "", false
}

func (a ktAdapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	ch := f.Named(n)
	if len(ch) < 2 || f.Type(ch[1]) != "call_suffix" {
		return nil
	}
	fn, suffix := ch[0], ch[1]
	c := &syntax.Call{Node: n}
	if name, ok := ktDotted(f, fn); ok {
		c.Callee = f.Canonical(name)
		if f.Type(fn) == "navigation_expression" {
			c.Line = f.Line(f.Named(fn)[1])
		}
	} else if f.Type(fn) == "navigation_expression" {
		parts := f.Named(fn)
		if len(parts) != 2 {
			return nil
		}
		id := f.FirstOfType(parts[1], "simple_identifier")
		if id == nil {
			return nil
		}
		c.Method = f.Text(id)
		c.Callee = "?." + c.Method
		c.Recv = parts[0]
		c.Line = f.Line(id)
	} else {
		return nil
	}
	c.Args = a.args(f, f.FirstOfType(suffix, "value_arguments"))
	if lam := f.FirstOfType(suffix, "annotated_lambda"); lam != nil {
		c.Args = append(c.Args, syntax.Arg{Val: syntax.Value{Kind: syntax.Func, Node: lam, Text: "{...}"}})
	}
	if verbSet[c.Method] || verbSet[c.Callee] {
		c.Prefix = a.routePrefix(f)
	}
	return c
}

var verbSet = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true}

// routePrefix joins the paths of enclosing Ktor route("/x") { } blocks.
func (a ktAdapter) routePrefix(f *syntax.File) string {
	prefix := ""
	for _, s := range f.Stack {
		if f.Type(s) != "call_expression" {
			continue
		}
		ch := f.Named(s)
		if len(ch) < 2 || f.Type(ch[0]) != "simple_identifier" || f.Text(ch[0]) != "route" {
			continue
		}
		args := a.args(f, f.FirstOfType(ch[1], "value_arguments"))
		if len(args) > 0 {
			if p, ok := f.String(args[0].Val); ok {
				prefix = syntax.JoinPath(prefix, p)
			}
		}
	}
	return prefix
}

func (a ktAdapter) annotation(f *syntax.File, n *ts.Node) *syntax.Call {
	inv := f.FirstOfType(n, "constructor_invocation")
	var typ *ts.Node
	if inv != nil {
		typ = f.FirstOfType(inv, "user_type")
	} else {
		typ = f.FirstOfType(n, "user_type")
	}
	if typ == nil {
		return nil
	}
	name := strings.ReplaceAll(f.Text(typ), " ", "")
	short := name[strings.LastIndex(name, ".")+1:]
	cls := ktOnClass(f)
	if classOnly[short] && cls {
		return nil
	}
	c := &syntax.Call{Callee: f.Canonical(name), Annotation: true, Node: n}
	if inv != nil {
		c.Args = a.args(f, f.FirstOfType(inv, "value_arguments"))
	}
	if !cls {
		c.Prefix = a.classPrefix(f)
	}
	return c
}

func ktOnClass(f *syntax.File) bool {
	p := f.Parent()
	if p == nil || f.Type(p) != "modifiers" || len(f.Stack) < 2 {
		return false
	}
	t := f.Type(f.Stack[len(f.Stack)-2])
	return t == "class_declaration" || t == "object_declaration"
}

func (a ktAdapter) classPrefix(f *syntax.File) string {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		cls := f.Stack[i]
		if f.Type(cls) != "class_declaration" {
			continue
		}
		mods := f.FirstOfType(cls, "modifiers")
		if mods == nil {
			return ""
		}
		for _, an := range f.Named(mods) {
			inv := f.FirstOfType(an, "constructor_invocation")
			if inv == nil {
				continue
			}
			name := f.Text(f.FirstOfType(inv, "user_type"))
			name = name[strings.LastIndex(name, ".")+1:]
			if name != "RequestMapping" && name != "Path" && name != "Controller" {
				continue
			}
			c := &syntax.Call{Args: a.args(f, f.FirstOfType(inv, "value_arguments"))}
			if v, ok := f.Lookup(c, syntax.R(syntax.P(0), syntax.K("value"), syntax.K("path"))); ok {
				if v.Kind == syntax.List && len(v.Items) > 0 {
					v = v.Items[0]
				}
				s, _ := f.Show(v)
				return "/" + strings.TrimPrefix(s, "/")
			}
		}
		return ""
	}
	return ""
}

func (a ktAdapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	for _, va := range f.Named(n) {
		if f.Type(va) != "value_argument" {
			continue
		}
		ch := f.Named(va)
		if len(ch) == 0 {
			continue
		}
		if len(ch) >= 2 && f.Type(ch[0]) == "simple_identifier" && strings.Contains(f.Text(va)[len(f.Text(ch[0])):], "=") {
			out = append(out, syntax.Arg{Key: f.Text(ch[0]), Val: a.Value(f, ch[len(ch)-1])})
			continue
		}
		out = append(out, syntax.Arg{Val: a.Value(f, ch[len(ch)-1])})
	}
	return out
}

func (a ktAdapter) Value(f *syntax.File, n *ts.Node) syntax.Value {
	v := syntax.Value{Node: n, Text: syntax.Short(f.Text(n))}
	if n == nil {
		return v
	}
	switch f.Type(n) {
	case "string_literal", "multiline_string_literal":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "interpolated_identifier", "interpolated_expression":
				b.WriteString("{" + strings.Trim(f.Text(ch), "${}") + "}")
				v.Dynamic = true
			default:
				b.WriteString(f.Text(ch))
			}
		}
		// the $ of $name sits in the text before the interpolation
		v.Str = strings.ReplaceAll(b.String(), "${", "{")
	case "integer_literal", "long_literal", "real_literal", "hex_literal":
		v.Kind, v.Str = syntax.Num, strings.TrimRight(strings.ReplaceAll(f.Text(n), "_", ""), "lLfF")
	case "boolean_literal":
		v.Kind, v.Str = syntax.Bool, f.Text(n)
	case "null_literal":
		v.Kind = syntax.Null
	case "simple_identifier":
		if f.Text(n) == "null" {
			v.Kind = syntax.Null
		} else {
			v.Kind, v.Str = syntax.Ident, f.Text(n)
		}
	case "collection_literal":
		v.Kind = syntax.List
		for _, ch := range f.Named(n) {
			v.Items = append(v.Items, a.Value(f, ch))
		}
	case "call_expression":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
		if v.Call != nil && listCalls[v.Call.Method] {
			v.Kind = syntax.List
			for _, arg := range v.Call.Args {
				v.Items = append(v.Items, arg.Val)
			}
		}
	case "lambda_literal", "anonymous_function", "callable_reference":
		v.Kind = syntax.Func
	case "parenthesized_expression":
		if ch := f.Named(n); len(ch) == 1 {
			return a.Value(f, ch[0])
		}
	case "additive_expression":
		ch := f.Named(n)
		if len(ch) == 2 && strings.Contains(f.Text(n), "+") {
			l, r := a.Value(f, ch[0]), a.Value(f, ch[1])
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

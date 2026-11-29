// Package php reads PHP services (Laravel, Symfony, Slim and plain PHP)
// with the tree-sitter PHP grammar.
package php

import (
	"path"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/php"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Language is the PHP language definition.
var Language = &syntax.Language{
	ID:       "php",
	Name:     "PHP",
	Exts:     []string{".php"},
	Grammar:  func(string) *ts.Language { return grammar.Language() },
	IsTest:   isTest,
	Ignore:   ignore,
	Adapter:  adapter{},
	Libs:     libs,
	Rules:    rules,
	EnvBases: []string{"_ENV", "_SERVER"},
	Hooks:    hooks,
}

// New returns the PHP extractor.
func New() *syntax.Extractor { return syntax.New(Language) }

func isTest(p string) bool {
	if strings.HasSuffix(path.Base(p), "Test.php") {
		return true
	}
	return strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/") || strings.HasPrefix(p, "test/")
}

func ignore(p string) bool {
	return strings.Contains(p, "vendor/") || strings.Contains(p, "storage/framework/") || strings.Contains(p, "bootstrap/cache/") ||
		strings.Contains(p, "var/cache/") || strings.HasSuffix(p, ".blade.php") || strings.Contains(p, "/GPBMetadata/")
}

type adapter struct{}

func (adapter) Skip(*syntax.File, *ts.Node) bool { return false }

func (a adapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "namespace_use_declaration":
		for _, cl := range f.Named(n) {
			if f.Type(cl) != "namespace_use_clause" {
				continue
			}
			var name, alias string
			for _, ch := range f.Named(cl) {
				switch f.Type(ch) {
				case "qualified_name", "name", "namespace_name":
					if name == "" {
						name = qname(f.Text(ch))
					}
				}
			}
			if al := f.Field(cl, "alias"); al != nil {
				alias = f.Text(al)
			}
			if name == "" {
				continue
			}
			f.AddImport(name, cl)
			if alias == "" {
				alias = name[strings.LastIndex(name, ".")+1:]
			}
			f.Alias(alias, name)
		}
	case "function_call_expression", "scoped_call_expression", "member_call_expression", "nullsafe_member_call_expression", "object_creation_expression":
		f.AddCall(a.call(f, n))
	case "attribute":
		c := &syntax.Call{Node: n, Annotation: true}
		name := ""
		for _, ch := range f.Named(n) {
			if t := f.Type(ch); t == "name" || t == "qualified_name" {
				name = qname(f.Text(ch))
				break
			}
		}
		if name == "" {
			return
		}
		c.Callee = f.Canonical(name)
		c.Method = name[strings.LastIndex(name, ".")+1:]
		c.Args = a.args(f, f.Field(n, "parameters"))
		if c.Method == "Route" && a.onClass(f) {
			return // read by classPrefix
		}
		c.Prefix = a.classPrefix(f)
		f.AddCall(c)
	case "subscript_expression":
		ch := f.Named(n)
		if len(ch) == 2 && f.Type(ch[0]) == "variable_name" {
			if k, ok := f.String(a.Value(f, ch[1])); ok {
				f.AddAccess(strings.TrimPrefix(f.Text(ch[0]), "$"), k, n, a.fallback(f, n))
			}
		}
	case "const_declaration":
		for _, el := range f.Named(n) {
			if ch := f.Named(el); f.Type(el) == "const_element" && len(ch) == 2 {
				v := a.Value(f, ch[1])
				v.Node = ch[1]
				f.Consts[f.Text(ch[0])] = v
			}
		}
	case "assignment_expression":
		left := f.Field(n, "left")
		if t := f.Type(left); t == "member_access_expression" || t == "scoped_property_access_expression" {
			f.AddAssign(strings.ReplaceAll(strings.ReplaceAll(f.Text(left), "->", "."), "$", ""), a.Value(f, f.Field(n, "right")), n)
		}
	case "class_declaration":
		queueJob(f, n, a)
	}
}

// qname turns App\Http\Client into App.Http.Client.
func qname(s string) string {
	return strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(s), `\`), `\`, ".")
}

func (a adapter) onClass(f *syntax.File) bool {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		switch f.Type(f.Stack[i]) {
		case "method_declaration", "function_definition":
			return false
		case "class_declaration":
			return true
		}
	}
	return false
}

// classPrefix returns the path of a class-level #[Route('/api')].
func (a adapter) classPrefix(f *syntax.File) string {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		n := f.Stack[i]
		if f.Type(n) != "class_declaration" {
			continue
		}
		al := f.Field(n, "attributes")
		if al == nil {
			al = f.FirstOfType(n, "attribute_list")
		}
		if al == nil {
			return ""
		}
		for _, g := range f.Named(al) {
			for _, at := range f.Named(g) {
				if f.Type(at) != "attribute" {
					continue
				}
				nm := f.FirstOfType(at, "name", "qualified_name")
				if nm == nil || !strings.HasSuffix(f.Text(nm), "Route") {
					continue
				}
				for _, arg := range a.args(f, f.Field(at, "parameters")) {
					if arg.Key == "" || arg.Key == "path" {
						if s, ok := f.String(arg.Val); ok {
							return s
						}
					}
				}
			}
		}
		return ""
	}
	return ""
}

// fallback returns the default in $_ENV['X'] ?? 'd'.
func (a adapter) fallback(f *syntax.File, n *ts.Node) string {
	p := f.Parent()
	if p == nil || f.Type(p) != "binary_expression" {
		return ""
	}
	l := f.Field(p, "left")
	if l == nil || l.StartByte() != n.StartByte() || !strings.Contains(f.Text(p)[len(f.Text(l)):], "??") {
		return ""
	}
	return f.Plain(a.Value(f, f.Field(p, "right")))
}

func dotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "name", "qualified_name", "relative_scope":
		return qname(f.Text(n)), true
	case "variable_name":
		return strings.TrimPrefix(f.Text(n), "$"), true
	case "member_access_expression", "nullsafe_member_access_expression":
		o, ok := dotted(f, f.Field(n, "object"))
		if !ok {
			return "", false
		}
		return o + "." + f.Text(f.Field(n, "name")), true
	case "class_constant_access_expression":
		return qname(f.Text(n)), true
	}
	return "", false
}

func (a adapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	c := &syntax.Call{Node: n}
	var args *ts.Node
	switch f.Type(n) {
	case "object_creation_expression":
		c.New = true
		var cls *ts.Node
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "name", "qualified_name":
				cls = ch
			case "arguments":
				args = ch
			}
		}
		if cls == nil {
			return nil
		}
		name := qname(f.Text(cls))
		if strings.Contains(name, ".") {
			// a fully qualified class needs no use statement
			f.AddImport(name, cls)
		}
		c.Callee = f.Canonical(name)
		c.Method = name[strings.LastIndex(name, ".")+1:]
		if strings.HasPrefix(f.Text(cls), `\`) {
			c.Callee = name
		}
	case "function_call_expression":
		name, ok := dotted(f, f.Field(n, "function"))
		if !ok {
			return nil
		}
		c.Callee, c.Method = name, name[strings.LastIndex(name, ".")+1:]
		args = f.Field(n, "arguments")
	case "scoped_call_expression":
		c.Method = f.Text(f.Field(n, "name"))
		scope, ok := dotted(f, f.Field(n, "scope"))
		if !ok {
			return nil
		}
		c.Callee = f.Canonical(scope) + "." + c.Method
		args = f.Field(n, "arguments")
	default: // member calls
		c.Method = f.Text(f.Field(n, "name"))
		obj := f.Field(n, "object")
		if o, ok := dotted(f, obj); ok {
			c.Callee = f.Canonical(o) + "." + c.Method
		} else {
			c.Callee = "?." + c.Method
			c.Recv = obj
		}
		c.Line = f.Line(f.Field(n, "name"))
		args = f.Field(n, "arguments")
	}
	c.Args = a.args(f, args)
	if routeMethods[c.Method] {
		c.Prefix = routePrefix(f, a)
	}
	return c
}

var routeMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "options": true, "any": true, "match": true, "resource": true, "apiResource": true, "view": true, "redirect": true}

func (a adapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	ch := f.Named(n)
	for i, arg := range ch {
		if f.Type(arg) != "argument" {
			continue
		}
		key := ""
		if nm := f.Field(arg, "name"); nm != nil {
			key = f.Text(nm)
		}
		inner := f.Named(arg)
		if len(inner) == 0 {
			continue
		}
		v := a.Value(f, inner[len(inner)-1])
		// the options array at the end of a call reads like named
		// arguments: new Client(['timeout' => 5])
		if key == "" && i == len(ch)-1 && v.Kind == syntax.Map && len(v.Pairs) > 0 {
			out = append(out, v.Pairs...)
			continue
		}
		out = append(out, syntax.Arg{Key: key, Val: v})
	}
	return out
}

// routePrefix collects Route::prefix('api')->group(...) and
// Route::group(['prefix' => 'api'], ...) around a route, plus Slim
// $app->group('/api', ...).
func routePrefix(f *syntax.File, a adapter) string {
	pre := ""
	for i := 0; i < len(f.Stack)-1; i++ {
		n := f.Stack[i]
		t := f.Type(n)
		if t != "member_call_expression" && t != "scoped_call_expression" {
			continue
		}
		if f.Text(f.Field(n, "name")) != "group" {
			continue
		}
		c := a.call(f, n)
		if c == nil {
			continue
		}
		// group('/api', fn) or group(['prefix' => 'api'], fn)
		for _, arg := range c.Args {
			if arg.Key == "prefix" {
				if s, ok := f.String(arg.Val); ok {
					pre += "/" + strings.Trim(s, "/")
				}
			}
		}
		if p := c.Positional(); len(p) > 1 {
			if s, ok := f.String(p[0]); ok {
				pre += "/" + strings.Trim(s, "/")
			}
			for _, kv := range p[0].Pairs {
				if s, ok := f.String(kv.Val); ok && kv.Key == "prefix" {
					pre += "/" + strings.Trim(s, "/")
				}
			}
		}
		// ->prefix('api') earlier in the chain
		for o := f.Field(n, "object"); o != nil; o = f.Field(o, "object") {
			ot := f.Type(o)
			if ot != "member_call_expression" && ot != "scoped_call_expression" {
				break
			}
			if f.Text(f.Field(o, "name")) == "prefix" {
				if oc := a.call(f, o); oc != nil {
					if s, ok := firstString(f, oc); ok {
						pre = pre + "/" + strings.Trim(s, "/")
					}
				}
			}
			if ot == "scoped_call_expression" {
				break
			}
		}
	}
	return pre
}

func firstString(f *syntax.File, c *syntax.Call) (string, bool) {
	p := c.Positional()
	if len(p) == 0 {
		return "", false
	}
	return f.String(p[0])
}

func (a adapter) Value(f *syntax.File, n *ts.Node) syntax.Value {
	v := syntax.Value{Node: n, Text: syntax.Short(f.Text(n))}
	if n == nil {
		return v
	}
	switch f.Type(n) {
	case "string", "encapsed_string", "heredoc", "nowdoc":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "string_content", "string_value", "escape_sequence", "heredoc_body", "nowdoc_body", "nowdoc_string":
				b.WriteString(f.Text(ch))
			case "variable_name", "member_access_expression", "subscript_expression", "dynamic_variable_name":
				b.WriteString("{" + strings.TrimPrefix(f.Text(ch), "$") + "}")
				v.Dynamic = true
			default:
				if f.Type(ch) != "heredoc_start" && f.Type(ch) != "heredoc_end" {
					b.WriteString("{" + f.Text(ch) + "}")
					v.Dynamic = true
				}
			}
		}
		v.Str = b.String()
	case "integer", "float":
		v.Kind, v.Str = syntax.Num, strings.ReplaceAll(f.Text(n), "_", "")
	case "boolean":
		v.Kind, v.Str = syntax.Bool, strings.ToLower(f.Text(n))
	case "null":
		v.Kind = syntax.Null
	case "name", "qualified_name":
		v.Kind, v.Str = syntax.Ident, qname(f.Text(n))
	case "class_constant_access_expression":
		// self::LEDGER and static::LEDGER read the class constant
		t := f.Text(n)
		if strings.HasPrefix(t, "self::") || strings.HasPrefix(t, "static::") {
			t = t[strings.Index(t, "::")+2:]
		}
		v.Kind, v.Str = syntax.Ident, qname(strings.ReplaceAll(t, "::", "."))
	case "variable_name":
		v.Kind, v.Str = syntax.Ident, f.Text(n)
	case "array_creation_expression":
		v.Kind = syntax.List
		for _, el := range f.Named(n) {
			if f.Type(el) != "array_element_initializer" {
				continue
			}
			ch := f.Named(el)
			if len(ch) == 2 {
				k := a.Value(f, ch[0])
				key := k.Str
				if k.Kind != syntax.Str {
					key = k.Text
				}
				v.Pairs = append(v.Pairs, syntax.Arg{Key: key, Val: a.Value(f, ch[1])})
			} else if len(ch) == 1 {
				v.Items = append(v.Items, a.Value(f, ch[0]))
			}
		}
		if len(v.Pairs) > 0 {
			v.Kind = syntax.Map
		}
	case "function_call_expression", "scoped_call_expression", "member_call_expression", "object_creation_expression", "nullsafe_member_call_expression":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
	case "anonymous_function", "arrow_function", "anonymous_function_creation_expression":
		v.Kind = syntax.Func
	case "parenthesized_expression", "cast_expression":
		if ch := f.Named(n); len(ch) > 0 {
			return a.Value(f, ch[len(ch)-1])
		}
	case "binary_expression":
		l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
		ls, lok := f.String(l)
		rs, rok := f.String(r)
		if strings.Contains(f.Text(n)[len(f.Text(f.Field(n, "left"))):], ".") && (lok || rok) {
			if !lok {
				ls, v.Dynamic = "{"+l.Text+"}", true
			}
			if !rok {
				rs, v.Dynamic = "{"+r.Text+"}", true
			}
			v.Kind, v.Str = syntax.Str, ls+rs
		}
	}
	return v
}

// queueJob reports Laravel jobs (implements ShouldQueue) and their
// $tries, $timeout and $backoff properties.
func queueJob(f *syntax.File, n *ts.Node, a adapter) {
	head := f.Text(n)
	if i := strings.Index(head, "{"); i > 0 {
		head = head[:i]
	}
	if !strings.Contains(head, "ShouldQueue") {
		return
	}
	name := f.Text(f.Field(n, "name"))
	f.Fact(inventory.KindDependency, "queue", "Laravel queue", "job "+name, f.Line(n), inventory.Declared, map[string]string{"job": name})
	body := f.Field(n, "body")
	for _, pd := range f.Named(body) {
		if f.Type(pd) != "property_declaration" {
			continue
		}
		el := f.FirstOfType(pd, "property_element")
		if el == nil {
			continue
		}
		ch := f.Named(el)
		if len(ch) < 2 {
			continue
		}
		prop := strings.TrimPrefix(f.Text(ch[0]), "$")
		val := ch[len(ch)-1]
		if f.Type(val) == "property_initializer" {
			if vc := f.Named(val); len(vc) > 0 {
				val = vc[0]
			}
		}
		show := f.Plain(a.Value(f, val))
		attrs := map[string]string{"job": name}
		switch prop {
		case "tries", "maxExceptions":
			f.Fact(inventory.KindResilience, "retry", show, name+"::$"+prop, f.Line(pd), inventory.Declared, attrs)
		case "timeout":
			f.Fact(inventory.KindResilience, "timeout", show, name+"::$timeout", f.Line(pd), inventory.Declared, attrs)
		case "queue":
			f.Fact(inventory.KindDependency, "queue", show, name+"::$queue", f.Line(pd), inventory.Declared, attrs)
		}
	}
}

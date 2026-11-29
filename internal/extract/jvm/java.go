// Package jvm reads Java and Kotlin services, plus the Spring config files
// and build manifests that sit next to them.
package jvm

import (
	"regexp"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	javagrammar "github.com/odvcencio/gotreesitter/grammars/java"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Java is the Java language definition.
var Java = &syntax.Language{
	ID:      "java",
	Name:    "Java",
	Exts:    []string{".java"},
	Grammar: func(string) *ts.Language { return javagrammar.Language() },
	IsTest:  isTest,
	Ignore:  ignore,
	Adapter: javaAdapter{},
	Libs:    libs,
	Rules:   rules,
	Hooks:   hooks,
}

// NewJava returns the Java extractor.
func NewJava() *syntax.Extractor { return syntax.New(Java) }

var testRe = regexp.MustCompile(`(Test|Tests|IT|Spec)\.(java|kt)$`)

func isTest(p string) bool {
	if testRe.MatchString(p) {
		return true
	}
	return strings.Contains(p, "src/test/") || strings.Contains(p, "src/integrationTest/") ||
		strings.Contains(p, "src/androidTest/") || strings.HasPrefix(p, "test/")
}

func ignore(p string) bool {
	return strings.Contains(p, "/generated/") || strings.Contains(p, "/build/") || strings.HasPrefix(p, "build/") ||
		strings.HasSuffix(p, ".gradle.kts")
}

// insecureTLS are names whose mere use turns certificate checks off.
var insecureTLS = map[string]bool{
	"InsecureTrustManagerFactory": true, "NoopHostnameVerifier": true, "TrustAllStrategy": true,
	"ALLOW_ALL_HOSTNAME_VERIFIER": true, "TrustSelfSignedStrategy": true,
}

const tlsMsg = "TLS certificate checks are turned off here, so the connection can be intercepted. Fine in a test, risky anywhere else."

// classOnly are annotations that only give a path prefix when they sit on
// a class. They are read by classPrefix rather than recorded.
var classOnly = map[string]bool{"RequestMapping": true, "Path": true}

var jaxrsVerbs = map[string]bool{"GET": true, "POST": true, "PUT": true, "DELETE": true, "PATCH": true, "HEAD": true, "OPTIONS": true}

type javaAdapter struct{}

func (javaAdapter) Skip(*syntax.File, *ts.Node) bool { return false }

func (a javaAdapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "import_declaration":
		id := f.FirstOfType(n, "scoped_identifier", "identifier")
		if id == nil {
			return
		}
		p := f.Text(id)
		f.AddImport(p, n)
		if f.FirstOfType(n, "asterisk") == nil {
			f.Alias(p[strings.LastIndex(p, ".")+1:], p)
		}
	case "method_invocation", "object_creation_expression":
		f.AddCall(a.call(f, n))
	case "annotation", "marker_annotation":
		name := f.Text(f.Field(n, "name"))
		short := name[strings.LastIndex(name, ".")+1:]
		if classOnly[short] && onClass(f) {
			return
		}
		c := &syntax.Call{Callee: f.Canonical(name), Annotation: true, Node: n}
		c.Args = a.args(f, f.Field(n, "arguments"))
		if !onClass(f) {
			c.Prefix = a.classPrefix(f)
			if jaxrsVerbs[short] {
				c.Args = a.siblingPath(f)
			}
		}
		f.AddCall(c)
	case "field_declaration":
		mods := f.FirstOfType(n, "modifiers")
		if mods == nil || !strings.Contains(f.Text(mods), "static") || !strings.Contains(f.Text(mods), "final") {
			return
		}
		for _, d := range f.Named(n) {
			if f.Type(d) != "variable_declarator" {
				continue
			}
			if v := f.Field(d, "value"); v != nil {
				val := a.Value(f, v)
				val.Node = v
				f.Consts[f.Text(f.Field(d, "name"))] = val
			}
		}
	case "assignment_expression":
		left := f.Field(n, "left")
		if t := f.Type(left); t == "field_access" || t == "identifier" {
			f.AddAssign(f.Text(left), a.Value(f, f.Field(n, "right")), n)
		}
	case "method_declaration":
		if f.Text(f.Field(n, "name")) == "main" {
			if mods := f.FirstOfType(n, "modifiers"); mods != nil && strings.Contains(f.Text(mods), "static") {
				f.Fact(inventory.KindEntrypoint, "main", f.Path, "static void main", f.Line(n), inventory.Declared, nil)
			}
		}
	case "identifier", "type_identifier":
		if insecureTLS[f.Text(n)] {
			f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, f.Line(n))
		}
	}
}

// onClass reports whether the annotation being visited sits on a type
// declaration rather than a method or field.
func onClass(f *syntax.File) bool {
	p := f.Parent()
	if p == nil || f.Type(p) != "modifiers" || len(f.Stack) < 2 {
		return false
	}
	switch f.Type(f.Stack[len(f.Stack)-2]) {
	case "class_declaration", "interface_declaration", "record_declaration", "enum_declaration":
		return true
	}
	return false
}

// classPrefix returns the path from @RequestMapping, @Path or Micronaut's
// @Controller on the enclosing class.
func (a javaAdapter) classPrefix(f *syntax.File) string {
	for i := len(f.Stack) - 1; i >= 0; i-- {
		cls := f.Stack[i]
		switch f.Type(cls) {
		case "class_declaration", "interface_declaration", "record_declaration":
		default:
			continue
		}
		mods := f.FirstOfType(cls, "modifiers")
		if mods == nil {
			return ""
		}
		for _, an := range f.Named(mods) {
			if t := f.Type(an); t != "annotation" {
				continue
			}
			name := f.Text(f.Field(an, "name"))
			name = name[strings.LastIndex(name, ".")+1:]
			if name != "RequestMapping" && name != "Path" && name != "Controller" {
				continue
			}
			c := &syntax.Call{Args: a.args(f, f.Field(an, "arguments"))}
			if v, ok := f.Lookup(c, syntax.R(syntax.P(0), syntax.K("value"), syntax.K("path"))); ok {
				if v.Kind == syntax.List && len(v.Items) > 0 {
					v = v.Items[0]
				}
				if s, ok := f.Show(v); ok || s != "" {
					return "/" + strings.TrimPrefix(s, "/")
				}
			}
		}
		return ""
	}
	return ""
}

// siblingPath returns the arguments of a JAX-RS @Path next to @GET.
func (a javaAdapter) siblingPath(f *syntax.File) []syntax.Arg {
	mods := f.Parent()
	if mods == nil {
		return nil
	}
	for _, an := range f.Named(mods) {
		if f.Type(an) == "annotation" && strings.HasSuffix(f.Text(f.Field(an, "name")), "Path") {
			return a.args(f, f.Field(an, "arguments"))
		}
	}
	return nil
}

func javaDotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "identifier", "this", "type_identifier":
		return f.Text(n), true
	case "field_access":
		obj, ok := javaDotted(f, f.Field(n, "object"))
		if !ok {
			return "", false
		}
		return obj + "." + f.Text(f.Field(n, "field")), true
	case "scoped_identifier", "scoped_type_identifier":
		return strings.ReplaceAll(f.Text(n), " ", ""), true
	case "generic_type":
		ch := f.Named(n)
		if len(ch) > 0 {
			return javaDotted(f, ch[0])
		}
	}
	return "", false
}

func (a javaAdapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	c := &syntax.Call{Node: n}
	if f.Type(n) == "object_creation_expression" {
		c.New = true
		name, ok := javaDotted(f, f.Field(n, "type"))
		if !ok {
			return nil
		}
		c.Callee = f.Canonical(name)
	} else {
		name := f.Text(f.Field(n, "name"))
		obj := f.Field(n, "object")
		c.Line = f.Line(f.Field(n, "name"))
		if obj == nil {
			c.Callee = f.Canonical(name)
		} else if d, ok := javaDotted(f, obj); ok {
			c.Callee = f.Canonical(d + "." + name)
		} else {
			c.Method = name
			c.Callee = "?." + name
			c.Recv = obj
		}
	}
	c.Args = a.args(f, f.Field(n, "arguments"))
	return c
}

func (a javaAdapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	for _, ch := range f.Named(n) {
		if f.Type(ch) == "element_value_pair" {
			out = append(out, syntax.Arg{Key: f.Text(f.Field(ch, "key")), Val: a.Value(f, f.Field(ch, "value"))})
			continue
		}
		out = append(out, syntax.Arg{Val: a.Value(f, ch)})
	}
	return out
}

func (a javaAdapter) Value(f *syntax.File, n *ts.Node) syntax.Value {
	v := syntax.Value{Node: n, Text: syntax.Short(f.Text(n))}
	if n == nil {
		return v
	}
	switch f.Type(n) {
	case "string_literal", "text_block":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			b.WriteString(f.Text(ch))
		}
		if len(f.Named(n)) == 0 {
			b.WriteString(strings.Trim(f.Text(n), `"`))
		}
		v.Str = b.String()
	case "decimal_integer_literal", "hex_integer_literal", "decimal_floating_point_literal", "octal_integer_literal", "binary_integer_literal":
		v.Kind, v.Str = syntax.Num, strings.TrimRight(strings.ReplaceAll(f.Text(n), "_", ""), "lLfFdD")
	case "true", "false":
		v.Kind, v.Str = syntax.Bool, f.Text(n)
	case "null_literal":
		v.Kind = syntax.Null
	case "identifier":
		v.Kind, v.Str = syntax.Ident, f.Text(n)
	case "array_initializer", "element_value_array_initializer":
		v.Kind = syntax.List
		for _, ch := range f.Named(n) {
			v.Items = append(v.Items, a.Value(f, ch))
		}
	case "method_invocation", "object_creation_expression":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
		if v.Call != nil && listCalls[v.Call.Method] {
			v.Kind = syntax.List
			for _, arg := range v.Call.Args {
				v.Items = append(v.Items, arg.Val)
			}
		}
	case "lambda_expression", "method_reference":
		v.Kind = syntax.Func
	case "parenthesized_expression", "cast_expression":
		ch := f.Named(n)
		if len(ch) > 0 {
			return a.Value(f, ch[len(ch)-1])
		}
	case "binary_expression":
		l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
		if strings.Contains(f.Text(n), "+") {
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

// listCalls build a list from their arguments: List.of("a", "b").
var listCalls = map[string]bool{"of": true, "asList": true, "listOf": true, "setOf": true, "arrayOf": true, "mutableListOf": true}

// Package python reads Python services with the tree-sitter Python grammar.
package python

import (
	"path"
	"regexp"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/python"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Language is the Python language definition.
var Language = &syntax.Language{
	ID:       "python",
	Name:     "Python",
	Exts:     []string{".py"},
	Grammar:  func(string) *ts.Language { return grammar.Language() },
	IsTest:   isTest,
	Ignore:   ignore,
	Adapter:  adapter{},
	Libs:     libs,
	Rules:    rules,
	EnvBases: []string{"os.environ"},
	Hooks:    []func(*syntax.File){djangoDebug},
}

// New returns the Python extractor.
func New() *syntax.Extractor { return syntax.New(Language) }

func isTest(p string) bool {
	base := path.Base(p)
	if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || base == "conftest.py" {
		return true
	}
	return strings.HasPrefix(p, "tests/") || strings.HasPrefix(p, "test/") || strings.Contains(p, "/tests/") || strings.Contains(p, "/test/")
}

func ignore(p string) bool {
	return strings.HasSuffix(p, "_pb2.py") || strings.HasSuffix(p, "_pb2_grpc.py") || strings.Contains(p, "/migrations/")
}

type adapter struct{}

func (adapter) Skip(*syntax.File, *ts.Node) bool { return false }

var mainRe = regexp.MustCompile(`__name__\s*==\s*['"]__main__['"]`)

func (a adapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "call":
		f.AddCall(a.call(f, n))
	case "decorator":
		// @retry or @app.get without parentheses
		if ch := f.Named(n); len(ch) == 1 && f.Type(ch[0]) != "call" {
			if name, ok := dotted(f, ch[0]); ok {
				f.AddCall(&syntax.Call{Callee: f.Canonical(name), Annotation: true, Node: ch[0]})
			}
		}
	case "import_statement":
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "dotted_name":
				f.AddImport(f.Text(ch), ch)
			case "aliased_import":
				name := f.Text(f.Field(ch, "name"))
				f.AddImport(name, ch)
				f.Alias(f.Text(f.Field(ch, "alias")), name)
			}
		}
	case "import_from_statement":
		mod := f.Field(n, "module_name")
		if mod == nil || f.Type(mod) == "relative_import" {
			return
		}
		m := f.Text(mod)
		f.AddImport(m, n)
		for _, ch := range f.Named(n) {
			if ch.StartByte() == mod.StartByte() {
				continue
			}
			switch f.Type(ch) {
			case "dotted_name":
				name := f.Text(ch)
				f.Alias(name, m+"."+name)
			case "aliased_import":
				name := f.Text(f.Field(ch, "name"))
				f.Alias(f.Text(f.Field(ch, "alias")), m+"."+name)
			}
		}
	case "subscript":
		base, ok := dotted(f, f.Field(n, "value"))
		if !ok {
			return
		}
		if key, ok := f.String(a.Value(f, f.Field(n, "subscript"))); ok {
			f.AddAccess(f.Canonical(base), key, n)
		}
	case "assignment":
		left, right := f.Field(n, "left"), f.Field(n, "right")
		if left == nil || right == nil {
			return
		}
		switch f.Type(left) {
		case "identifier":
			if moduleLevel(f) {
				v := a.Value(f, right)
				v.Node = right
				f.Consts[f.Text(left)] = v
			}
		case "attribute":
			f.AddAssign(f.Text(left), a.Value(f, right), n)
		}
	case "if_statement":
		if cond := f.Field(n, "condition"); cond != nil && mainRe.MatchString(f.Text(cond)) {
			f.Fact(inventory.KindEntrypoint, "main", f.Path, `if __name__ == "__main__"`, f.Line(n), inventory.Declared, nil)
		}
	case "class_definition":
		pydanticSettings(f, n, a)
	}
}

// moduleLevel reports whether the node being visited sits at the top of the
// module. Depending on the grammar build the statement may or may not be
// wrapped in an expression_statement.
func moduleLevel(f *syntax.File) bool {
	p := f.Parent()
	if p != nil && f.Type(p) == "expression_statement" && len(f.Stack) >= 2 {
		p = f.Stack[len(f.Stack)-2]
	}
	return p != nil && f.Type(p) == "module"
}

func dotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "identifier":
		return f.Text(n), true
	case "attribute":
		obj, ok := dotted(f, f.Field(n, "object"))
		if !ok {
			return "", false
		}
		return obj + "." + f.Text(f.Field(n, "attribute")), true
	}
	return "", false
}

func (a adapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	fn := f.Field(n, "function")
	c := &syntax.Call{Node: n}
	if p := f.Parent(); p != nil && f.Type(p) == "decorator" {
		c.Annotation = true
	}
	if name, ok := dotted(f, fn); ok {
		c.Callee = f.Canonical(name)
	} else if f.Type(fn) == "attribute" {
		c.Method = f.Text(f.Field(fn, "attribute"))
		c.Callee = "?." + c.Method
		c.Recv = f.Field(fn, "object")
	} else {
		return nil
	}
	if f.Type(fn) == "attribute" {
		c.Line = f.Line(f.Field(fn, "attribute"))
		if c.Annotation {
			c.Prefix = routerPrefix(f, a, f.Field(fn, "object"))
		}
	}
	c.Args = a.args(f, f.Field(n, "arguments"))
	return c
}

func (a adapter) args(f *syntax.File, n *ts.Node) []syntax.Arg {
	if n == nil || f.Type(n) != "argument_list" {
		return nil
	}
	var out []syntax.Arg
	for _, ch := range f.Named(n) {
		switch f.Type(ch) {
		case "keyword_argument":
			out = append(out, syntax.Arg{Key: f.Text(f.Field(ch, "name")), Val: a.Value(f, f.Field(ch, "value"))})
		case "list_splat", "dictionary_splat":
		default:
			out = append(out, syntax.Arg{Val: a.Value(f, ch)})
		}
	}
	return out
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
			switch f.Type(ch) {
			case "string_content", "escape_sequence":
				b.WriteString(f.Text(ch))
			case "interpolation":
				b.WriteString("{" + strings.Trim(f.Text(ch), "{}") + "}")
				v.Dynamic = true
			}
		}
		v.Str = b.String()
	case "concatenated_string":
		v.Kind = syntax.Str
		for _, ch := range f.Named(n) {
			cv := a.Value(f, ch)
			v.Str += cv.Str
			v.Dynamic = v.Dynamic || cv.Dynamic
		}
	case "integer", "float":
		v.Kind, v.Str = syntax.Num, f.Text(n)
	case "true", "false":
		v.Kind, v.Str = syntax.Bool, strings.ToLower(f.Text(n))
	case "none":
		v.Kind = syntax.Null
	case "identifier":
		v.Kind, v.Str = syntax.Ident, f.Text(n)
	case "dictionary":
		v.Kind = syntax.Map
		for _, p := range f.Named(n) {
			if f.Type(p) != "pair" {
				continue
			}
			k := a.Value(f, f.Field(p, "key"))
			key := k.Str
			if k.Kind != syntax.Str {
				key = k.Text
			}
			v.Pairs = append(v.Pairs, syntax.Arg{Key: key, Val: a.Value(f, f.Field(p, "value"))})
		}
	case "list", "tuple", "set":
		v.Kind = syntax.List
		for _, ch := range f.Named(n) {
			v.Items = append(v.Items, a.Value(f, ch))
		}
	case "call":
		v.Kind = syntax.CallV
		v.Call = f.Prep(a.call(f, n))
	case "lambda":
		v.Kind = syntax.Func
	case "parenthesized_expression":
		if ch := f.Named(n); len(ch) == 1 {
			return a.Value(f, ch[0])
		}
	case "binary_operator":
		l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
		ls, lok := f.String(l)
		rs, rok := f.String(r)
		if strings.Contains(f.Text(n), "+") && (lok || rok) {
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

// pydanticSettings reports the fields of a pydantic BaseSettings class as
// env vars. pydantic matches them case-insensitively, so they are shown
// upper case with any env_prefix.
func pydanticSettings(f *syntax.File, n *ts.Node, a adapter) {
	sup := f.Field(n, "superclasses")
	if sup == nil || !strings.Contains(f.Text(sup), "BaseSettings") {
		return
	}
	body := f.Field(n, "body")
	prefix := ""
	var fields []*ts.Node
	for _, st := range f.Named(body) {
		as := st
		if f.Type(st) == "expression_statement" {
			as = f.FirstOfType(st, "assignment")
		}
		if as == nil || f.Type(as) != "assignment" {
			continue
		}
		left := f.Field(as, "left")
		if f.Type(left) != "identifier" {
			continue
		}
		name := f.Text(left)
		if name == "model_config" {
			if m := regexp.MustCompile(`env_prefix\s*=\s*['"]([^'"]*)['"]`).FindStringSubmatch(f.Text(as)); m != nil {
				prefix = m[1]
			}
			continue
		}
		if f.Field(as, "type") != nil {
			fields = append(fields, as)
		}
	}
	for _, as := range fields {
		name := strings.ToUpper(prefix + f.Text(f.Field(as, "left")))
		attrs := map[string]string{"source": "pydantic BaseSettings"}
		if r := f.Field(as, "right"); r != nil {
			attrs["default"] = f.Plain(a.Value(f, r))
		}
		f.Fact(inventory.KindConfig, "env", name, "pydantic settings field", f.Line(as), inventory.Heuristic, attrs)
	}
}

// djangoDebug flags DEBUG = True in a Django settings module.
func djangoDebug(f *syntax.File) {
	if path.Base(f.Path) != "settings.py" && !strings.Contains(f.Path, "/settings/") {
		return
	}
	if v, ok := f.Consts["DEBUG"]; ok && v.Kind == syntax.Bool && v.Str == "true" {
		f.Gap("debug-mode-enabled", inventory.Medium, "DEBUG = True in Django settings shows stack traces and settings to anyone who triggers an error. Read it from the environment instead.", f.Line(v.Node))
	}
}

// routerPrefix returns the prefix of a module-level router, as in
// r = APIRouter(prefix="/api") or bp = Blueprint("x", __name__, url_prefix="/x").
func routerPrefix(f *syntax.File, a adapter, recv *ts.Node) string {
	if f.Type(recv) != "identifier" {
		return ""
	}
	v, ok := f.Consts[f.Text(recv)]
	if !ok || v.Kind != syntax.CallV || v.Call == nil {
		return ""
	}
	m := v.Call.Callee[strings.LastIndex(v.Call.Callee, ".")+1:]
	if m != "APIRouter" && m != "Blueprint" {
		return ""
	}
	for _, arg := range v.Call.Args {
		if arg.Key == "prefix" || arg.Key == "url_prefix" {
			if s, ok := f.String(arg.Val); ok {
				return s
			}
		}
	}
	return ""
}

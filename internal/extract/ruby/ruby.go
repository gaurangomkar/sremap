// Package ruby reads Ruby services (Rails, Sinatra, Grape, Sidekiq and
// plain Ruby) with the tree-sitter Ruby grammar.
package ruby

import (
	"path"
	"regexp"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/ruby"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Language is the Ruby language definition.
var Language = &syntax.Language{
	ID:       "ruby",
	Name:     "Ruby",
	Exts:     []string{".rb"},
	Files:    []string{"Gemfile", "config.ru"},
	Grammar:  func(string) *ts.Language { return grammar.Language() },
	IsTest:   isTest,
	Ignore:   ignore,
	Adapter:  adapter{},
	Libs:     libs,
	Rules:    rules,
	EnvBases: []string{"ENV"},
	Hooks:    hooks,
}

// New returns the Ruby extractor.
func New() *syntax.Extractor { return syntax.New(Language) }

func isTest(p string) bool {
	base := path.Base(p)
	if strings.HasSuffix(base, "_spec.rb") || strings.HasSuffix(base, "_test.rb") {
		return true
	}
	for _, d := range []string{"spec/", "test/", "features/"} {
		if strings.HasPrefix(p, d) || strings.Contains(p, "/"+d) {
			return true
		}
	}
	return false
}

func ignore(p string) bool {
	return strings.Contains(p, "vendor/") || strings.Contains(p, "db/migrate/") || strings.HasSuffix(p, "db/schema.rb") ||
		strings.HasSuffix(p, "_pb.rb") || strings.HasSuffix(p, "_services_pb.rb")
}

type adapter struct{}

func (adapter) Skip(*syntax.File, *ts.Node) bool { return false }

const tlsMsg = "Certificate validation is switched off here, so the connection can be intercepted. Fine in a test, risky anywhere else."

var mainRe = regexp.MustCompile(`__FILE__\s*==\s*\$(0|PROGRAM_NAME)|\$(0|PROGRAM_NAME)\s*==\s*__FILE__`)

func (a adapter) Visit(f *syntax.File, n *ts.Node) {
	switch f.Type(n) {
	case "call":
		c := a.call(f, n)
		if c == nil {
			return
		}
		switch c.Callee {
		case "require", "require_relative":
			if s, ok := firstString(f, c); ok && c.Callee == "require" {
				f.AddImport(s, n)
			}
			return
		case "include", "extend":
			for _, v := range c.Positional() {
				if v.Kind == syntax.Ident {
					f.AddImport(v.Str, n)
				}
			}
		case "gem":
			if path.Base(f.Path) == "Gemfile" {
				if s, ok := firstString(f, c); ok {
					f.AddImport(s, n)
				}
			}
		}
		f.AddCall(c)
	case "identifier":
		// a bare call with no arguments and no receiver, such as
		// health_check_routes, parses as an identifier
		if p := f.Parent(); p != nil && (f.Type(p) == "body_statement" || f.Type(p) == "program" || f.Type(p) == "do_block" || f.Type(p) == "block_body") {
			f.AddCall(&syntax.Call{Callee: f.Text(n), Method: f.Text(n), Node: n})
		}
	case "element_reference":
		base, ok := dotted(f, f.Field(n, "object"))
		if !ok {
			return
		}
		var key *ts.Node
		for _, ch := range f.Named(n) {
			if ch.StartByte() != f.Field(n, "object").StartByte() {
				key = ch
				break
			}
		}
		if k, ok := f.String(a.Value(f, key)); ok {
			f.AddAccess(base, k, n, a.fallback(f, n))
		}
	case "assignment", "operator_assignment":
		left, right := f.Field(n, "left"), f.Field(n, "right")
		if left == nil || right == nil {
			return
		}
		switch f.Type(left) {
		case "constant":
			v := a.Value(f, right)
			v.Node = right
			f.Consts[f.Text(left)] = v
		case "call":
			f.AddAssign(f.Text(left), a.Value(f, right), n)
		}
	case "scope_resolution":
		if strings.HasSuffix(f.Text(n), "VERIFY_NONE") {
			f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, f.Line(n))
		}
	case "if", "unless":
		if cond := f.Field(n, "condition"); cond != nil && mainRe.MatchString(f.Text(cond)) {
			f.Fact(inventory.KindEntrypoint, "main", f.Path, "if __FILE__ == $0", f.Line(n), inventory.Declared, nil)
		}
	case "class":
		if sup := f.Field(n, "superclass"); sup != nil {
			s := strings.TrimSpace(strings.TrimPrefix(f.Text(sup), "<"))
			f.AddImport(s, sup)
			switch s {
			case "Sinatra::Base", "Sinatra::Application":
				f.Fact(inventory.KindEntrypoint, "app", f.Path, "class "+f.Text(f.Field(n, "name"))+" < "+s, f.Line(n), inventory.Declared, nil)
			case "Grape::API":
				f.Fact(inventory.KindEntrypoint, "app", f.Path, "class "+f.Text(f.Field(n, "name"))+" < "+s, f.Line(n), inventory.Declared, nil)
			}
		}
	}
}

func firstString(f *syntax.File, c *syntax.Call) (string, bool) {
	p := c.Positional()
	if len(p) == 0 {
		return "", false
	}
	return f.String(p[0])
}

// fallback returns the default in ENV["X"] || "d".
func (a adapter) fallback(f *syntax.File, n *ts.Node) string {
	p := f.Parent()
	if p == nil || f.Type(p) != "binary" {
		return ""
	}
	l := f.Field(p, "left")
	if l == nil || l.StartByte() != n.StartByte() || !strings.Contains(f.Text(p)[len(f.Text(l)):], "||") {
		return ""
	}
	return f.Plain(a.Value(f, f.Field(p, "right")))
}

func dotted(f *syntax.File, n *ts.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch f.Type(n) {
	case "identifier", "constant", "self", "instance_variable", "class_variable", "global_variable":
		return f.Text(n), true
	case "scope_resolution":
		name := f.Text(f.Field(n, "name"))
		sc := f.Field(n, "scope")
		if sc == nil {
			return name, true
		}
		s, ok := dotted(f, sc)
		if !ok {
			return "", false
		}
		return s + "." + name, true
	case "call":
		// Rails.application.config: a chain of argument-free calls
		if f.Field(n, "arguments") != nil || f.Field(n, "block") != nil {
			return "", false
		}
		r := f.Field(n, "receiver")
		if r == nil {
			return f.Text(f.Field(n, "method")), true
		}
		s, ok := dotted(f, r)
		if !ok {
			return "", false
		}
		return s + "." + f.Text(f.Field(n, "method")), true
	}
	return "", false
}

// rootConst returns the leading constant path of a receiver, such as
// Aws::S3::Client for Aws::S3::Client.new, written with "::".
func rootConst(f *syntax.File, n *ts.Node) string {
	for n != nil {
		switch f.Type(n) {
		case "constant", "scope_resolution":
			return f.Text(n)
		case "call":
			n = f.Field(n, "receiver")
		default:
			return ""
		}
	}
	return ""
}

func (a adapter) call(f *syntax.File, n *ts.Node) *syntax.Call {
	m := f.Field(n, "method")
	if m == nil {
		return nil
	}
	c := &syntax.Call{Node: n, Method: f.Text(m)}
	recv := f.Field(n, "receiver")
	if recv == nil {
		c.Callee = c.Method
	} else {
		if name, ok := dotted(f, recv); ok {
			c.Callee = f.Canonical(name) + "." + c.Method
		} else {
			c.Callee = "?." + c.Method
			c.Recv = recv
		}
		c.Line = f.Line(m)
		// Rails apps autoload gems, so the constant in use is the import.
		if rc := rootConst(f, recv); rc != "" {
			f.AddImport(rc, recv)
		}
	}
	c.New = c.Method == "new"
	if c.New && c.Callee != "?.new" {
		c.Callee = strings.TrimSuffix(c.Callee, ".new")
	}
	c.Args = a.args(f, f.Field(n, "arguments"), recv == nil && routeMethods[c.Method])
	if b := f.Field(n, "block"); b != nil {
		bv := syntax.Value{Kind: syntax.Func, Node: b, Text: "do ... end"}
		// ENV.fetch("X") { "d" }: the block is the default
		if c.Callee == "ENV.fetch" {
			if d, ok := a.blockLiteral(f, b); ok {
				bv = d
			}
		}
		c.Args = append(c.Args, syntax.Arg{Val: bv})
	}
	if routeMethods[c.Method] && recv == nil {
		c.Prefix = routePrefix(f)
	}
	return c
}

func (a adapter) args(f *syntax.File, n *ts.Node, route bool) []syntax.Arg {
	if n == nil {
		return nil
	}
	var out []syntax.Arg
	for _, ch := range f.Named(n) {
		switch f.Type(ch) {
		case "pair":
			k := f.Field(ch, "key")
			key := a.key(f, k)
			if route && f.Type(k) == "string" {
				// get "up" => "rails/health#show": a path and its target
				out = append(out, syntax.Arg{Val: a.Value(f, k)}, syntax.Arg{Key: "to", Val: a.Value(f, f.Field(ch, "value"))})
				continue
			}
			out = append(out, syntax.Arg{Key: key, Val: a.Value(f, f.Field(ch, "value"))})
		case "block_argument", "splat_argument", "hash_splat_argument":
		default:
			out = append(out, syntax.Arg{Val: a.Value(f, ch)})
		}
	}
	return out
}

func (a adapter) key(f *syntax.File, k *ts.Node) string {
	t := f.Text(k)
	switch f.Type(k) {
	case "hash_key_symbol":
		return t
	case "simple_symbol":
		return strings.TrimPrefix(t, ":")
	case "string", "delimited_symbol":
		s := a.Value(f, k)
		return s.Str
	}
	return strings.TrimSuffix(t, ":")
}

var routeMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true,
	"match": true, "resources": true, "resource": true, "root": true, "route": true,
}

// routePrefix builds the path from enclosing namespace, scope, resources
// (Rails) and resource, namespace, group (Grape) blocks.
func routePrefix(f *syntax.File) string {
	pre := ""
	grape := f.HasImport("Grape::API") || f.HasImport("grape")
	for i := 0; i < len(f.Stack)-1; i++ {
		n := f.Stack[i]
		if f.Type(n) != "call" || f.Field(n, "receiver") != nil || f.Field(n, "block") == nil {
			continue
		}
		args := f.Field(n, "arguments")
		var first string
		var kw = map[string]string{}
		if args != nil {
			for _, ch := range f.Named(args) {
				if f.Type(ch) == "pair" {
					kw[adapter{}.key(f, f.Field(ch, "key"))] = strings.Trim(strings.TrimPrefix(f.Text(f.Field(ch, "value")), ":"), `"'`)
					continue
				}
				if first == "" {
					first = strings.Trim(strings.TrimPrefix(f.Text(ch), ":"), `"'`)
				}
			}
		}
		switch f.Text(f.Field(n, "method")) {
		case "namespace", "group", "segment":
			if first != "" {
				pre += "/" + strings.Trim(first, "/")
			}
		case "scope":
			if p := kw["path"]; p != "" {
				pre += "/" + strings.Trim(p, "/")
			} else if first != "" && kw["module"] == "" {
				pre += "/" + strings.Trim(first, "/")
			}
		case "resources", "resource", "route_param":
			if first == "" {
				continue
			}
			m := f.Text(f.Field(n, "method"))
			switch {
			case grape && m == "route_param":
				pre += "/:" + first
			case !grape && m == "resources":
				pre += "/" + first + "/:" + strings.TrimSuffix(first, "s") + "_id"
			default:
				pre += "/" + first
			}
		}
	}
	return pre
}

func (a adapter) Value(f *syntax.File, n *ts.Node) syntax.Value {
	v := syntax.Value{Node: n, Text: syntax.Short(f.Text(n))}
	if n == nil {
		return v
	}
	switch f.Type(n) {
	case "string", "delimited_symbol", "heredoc_body":
		v.Kind = syntax.Str
		var b strings.Builder
		for _, ch := range f.Named(n) {
			switch f.Type(ch) {
			case "string_content", "escape_sequence", "heredoc_content":
				b.WriteString(f.Text(ch))
			case "interpolation":
				b.WriteString("{" + strings.TrimSuffix(strings.TrimPrefix(f.Text(ch), "#{"), "}") + "}")
				v.Dynamic = true
			}
		}
		v.Str = b.String()
	case "simple_symbol":
		v.Kind, v.Str = syntax.Str, strings.TrimPrefix(f.Text(n), ":")
	case "integer", "float":
		v.Kind, v.Str = syntax.Num, strings.ReplaceAll(f.Text(n), "_", "")
	case "true", "false":
		v.Kind, v.Str = syntax.Bool, f.Text(n)
	case "nil":
		v.Kind = syntax.Null
	case "identifier", "constant", "scope_resolution":
		v.Kind, v.Str = syntax.Ident, f.Text(n)
	case "hash":
		v.Kind = syntax.Map
		for _, p := range f.Named(n) {
			if f.Type(p) == "pair" {
				v.Pairs = append(v.Pairs, syntax.Arg{Key: a.key(f, f.Field(p, "key")), Val: a.Value(f, f.Field(p, "value"))})
			}
		}
	case "array", "string_array", "symbol_array":
		v.Kind = syntax.List
		for _, ch := range f.Named(n) {
			cv := a.Value(f, ch)
			if f.Type(ch) == "bare_string" || f.Type(ch) == "bare_symbol" {
				cv.Kind, cv.Str = syntax.Str, f.Text(ch)
			}
			v.Items = append(v.Items, cv)
		}
	case "call":
		c := a.call(f, n)
		// URI("https://x") and URI.parse("https://x") are just the URL
		if c != nil && (c.Callee == "URI" || c.Callee == "URI.parse") {
			if s, ok := firstString(f, c); ok {
				v.Kind, v.Str = syntax.Str, s
				return v
			}
		}
		// ENV.fetch("X", "d") or ENV.fetch("X") { "d" }: show the default,
		// or {X} when there is none, as Spring placeholders are shown
		if c != nil && c.Callee == "ENV.fetch" {
			if name, ok := firstString(f, c); ok {
				p := c.Positional()
				if len(p) > 1 && (p[1].Kind == syntax.Str || p[1].Kind == syntax.Num) {
					v.Kind, v.Str = syntax.Str, p[1].Str
					return v
				}
				v.Kind, v.Str, v.Dynamic = syntax.Str, "{"+name+"}", true
				return v
			}
		}
		v.Kind = syntax.CallV
		v.Call = f.Prep(c)
	case "lambda", "do_block", "block":
		v.Kind = syntax.Func
	case "parenthesized_statements":
		if ch := f.Named(n); len(ch) == 1 {
			return a.Value(f, ch[0])
		}
	case "element_reference":
		// ENV["X"] used as a value: keep it readable
		v.Kind = syntax.Other
	case "binary":
		l, r := a.Value(f, f.Field(n, "left")), a.Value(f, f.Field(n, "right"))
		ls, lok := f.String(l)
		rs, rok := f.String(r)
		if strings.Contains(f.Text(n)[len(f.Text(f.Field(n, "left"))):], "+") && (lok || rok) {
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

// blockLiteral returns the value of a block whose body is one literal.
func (a adapter) blockLiteral(f *syntax.File, b *ts.Node) (syntax.Value, bool) {
	body := f.Named(b)
	if len(body) == 0 {
		return syntax.Value{}, false
	}
	last := body[len(body)-1]
	if t := f.Type(last); t == "block_body" || t == "body_statement" {
		ch := f.Named(last)
		if len(ch) != 1 {
			return syntax.Value{}, false
		}
		last = ch[0]
	}
	v := a.Value(f, last)
	return v, v.Kind == syntax.Str || v.Kind == syntax.Num
}

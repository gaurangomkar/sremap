// Package syntax is the shared engine for languages other than Go.
//
// Each language parses with a tree-sitter grammar (through gotreesitter,
// which is pure Go, so sremap stays a static binary). A small per-language
// adapter turns the syntax tree into a generic model: calls with positional
// and named arguments, map literals, member accesses such as
// process.env.PORT, assignments and imports. Rule tables then run on that
// model, so adding a library is usually one line and adding a language
// means writing an adapter and a rules file.
package syntax

import (
	ts "github.com/odvcencio/gotreesitter"
)

// ValueKind says what an argument value is.
type ValueKind int

const (
	Other ValueKind = iota
	Str
	Num
	Bool
	Null
	Map
	List
	CallV
	Ident
	Func // a lambda or function literal
)

// Value is a literal or expression found in an argument.
type Value struct {
	Kind ValueKind
	// Str holds the string for Str (interpolations become {expr}), the
	// number text for Num, "true" or "false" for Bool and the name for Ident.
	Str string
	// Dynamic is true when a string has interpolated parts.
	Dynamic bool
	// Text is the source text, on one line and clipped.
	Text  string
	Pairs []Arg   // Map entries, in source order
	Items []Value // List items
	Call  *Call   // when the value is a call or constructor
	Node  *ts.Node
}

// Arg is one argument. Key is empty for positional arguments.
type Arg struct {
	Key string
	Val Value
}

// Call is a function call, constructor, decorator or annotation.
type Call struct {
	// Callee is the dotted name, e.g. "requests.get" or "Route.get".
	// "::", "->" and "\" separators are written as dots. When the
	// receiver is not a plain name (a call, a literal) Callee is "?.method".
	Callee string
	Method string
	// Recv is the receiver node when it is not a plain dotted name, used
	// to link method chains.
	Recv       *ts.Node
	Args       []Arg
	New        bool // constructor
	Annotation bool // decorator, annotation or attribute
	// Prefix is a route prefix from an enclosing class or controller.
	Prefix string
	Node   *ts.Node
	Line   int

	next *Call // the call made on this call's result, if any
}

// Chain returns the calls made on this call's result, in order. For
// Counter.builder("x").description("y").register(r) called on the builder
// call it returns the description and register calls.
func (c *Call) Chain() []*Call {
	var out []*Call
	for n := c.next; n != nil && len(out) < 50; n = n.next {
		out = append(out, n)
	}
	return out
}

// Positional returns the positional arguments.
func (c *Call) Positional() []Value {
	var out []Value
	for _, a := range c.Args {
		if a.Key == "" {
			out = append(out, a.Val)
		}
	}
	return out
}

// Access is a keyed read from a well-known object, such as
// os.environ["X"], process.env.X or ENV["X"].
type Access struct {
	Base    string
	Key     string
	Default string // fallback written next to the read, e.g. X ?? "d"
	Node    *ts.Node
	Line    int
}

// Assign is an assignment to a member, such as client.Timeout = ... or
// http.read_timeout = 5.
type Assign struct {
	Target string // dotted target, e.g. "client.Timeout"
	Member string // last part of the target
	Val    Value
	Node   *ts.Node
	Line   int
}

// Import is an import, require, use or using statement.
type Import struct {
	Path string
	Line int
}

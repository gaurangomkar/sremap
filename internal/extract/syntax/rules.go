package syntax

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Lib maps an import path prefix to a fact, like the Go extractor's
// import table. The longest matching prefix wins.
type Lib struct {
	Prefix   string
	Kind     inventory.Kind
	Category string
	Label    string
}

// Ref says where in a call a value comes from. The first Ref in a list
// that finds something wins.
type Ref struct {
	Pos   int    // positional argument index, -1 for none
	Key   string // named argument, keyword or annotation element
	Field string // key inside a map literal (at Pos, or any map when Pos is -1)
	Chain string // first argument of this method later in the chain
	All   bool   // with Chain: collect every argument of every such call
	Pairs bool   // with All: the arguments are key, value pairs; keep the keys
}

// P is the positional argument i.
func P(i int) Ref { return Ref{Pos: i} }

// K is the named argument k.
func K(k string) Ref { return Ref{Pos: -1, Key: k} }

// F is the map field k inside positional argument i.
func F(i int, k string) Ref { return Ref{Pos: i, Field: k} }

// AnyF is the map field k in any map argument, or the named argument k.
func AnyF(k string) Ref { return Ref{Pos: -1, Field: k} }

// Ch is the first argument of method m later in the chain.
func Ch(m string) Ref { return Ref{Pos: -1, Chain: m} }

// ChAll collects every argument of every call to m later in the chain.
func ChAll(m string) Ref { return Ref{Pos: -1, Chain: m, All: true} }

// ChKeys collects the keys of tag("k", "v") style calls in the chain.
func ChKeys(m string) Ref { return Ref{Pos: -1, Chain: m, All: true, Pairs: true} }

// R is shorthand for a list of refs.
func R(refs ...Ref) []Ref { return refs }

// What a rule produces.
const (
	DoFact   = iota // a plain fact of Kind/Category
	DoRoute         // an HTTP endpoint
	DoMetric        // a metric
	DoFlag          // a command line flag (and an env fact for its env var)
	DoGap           // only the gap, no fact
)

// Rule turns matching calls into facts.
type Rule struct {
	// Match lists callee patterns:
	//   "a.b"   the callee is a.b or ends in ".a.b"
	//   "^a.b"  the callee is exactly a.b
	//   "*.m"   any call of method m on some receiver
	//   "a.*"   any callee starting with "a."
	Match   []string
	Imports []string // at least one import must start with one of these
	// Annotation: 1 only decorators/annotations, -1 never, 0 either.
	Annotation int
	// New: 1 only constructors, -1 never, 0 either.
	New int

	Do       int
	Kind     inventory.Kind
	Category string
	Label    string // name when Name finds nothing; "$file" means the file path
	NameFmt  string // printf format applied to the name, e.g. "AWS: %s"
	Name     []Ref
	Detail   []Ref
	Default  []Ref
	EnvVar   []Ref // for flags: the env var that can set it
	URL      bool  // the name is a URL or host: redact credentials
	Heur     bool  // matched on a method name, mark heuristic

	// Routes
	Method     string // fixed HTTP method; "" works it out from the call
	DefMethod  string // method when nothing else says, e.g. GET for Flask
	MethodFrom []Ref  // e.g. methods=["GET"]
	Path       []Ref  // defaults to P(0)
	Loose      bool   // path need not start with "/"
	Role       string // override the role worked out from the path

	// Metrics
	MType     string // counter, gauge...; "" works it out from the callee
	Help      []Ref
	Labels    []Ref
	Namespace []Ref
	Subsystem []Ref
	Unit      []Ref

	// NeedTimeout adds an http-client-no-timeout gap of this severity
	// when no timeout is passed to the call or set later in its chain.
	NeedTimeout inventory.Severity
	// Gap adds this gap whenever the rule matches.
	Gap    string
	GapSev inventory.Severity
	GapMsg string
	// When, if set, must return true for the rule to apply.
	When func(f *File, c *Call) bool
}

func matchPattern(p string, c *Call) bool {
	switch {
	case p == "*":
		return true
	case strings.HasPrefix(p, "^"):
		return c.Callee == p[1:]
	case strings.HasPrefix(p, "*."):
		return c.Method == p[2:] && strings.Contains(c.Callee, ".")
	case strings.HasSuffix(p, ".*"):
		return strings.HasPrefix(c.Callee, p[:len(p)-1])
	}
	return c.Callee == p || strings.HasSuffix(c.Callee, "."+p)
}

func (r *Rule) matches(f *File, c *Call) bool {
	if (r.Annotation == 1 && !c.Annotation) || (r.Annotation == -1 && c.Annotation) {
		return false
	}
	if (r.New == 1 && !c.New) || (r.New == -1 && c.New) {
		return false
	}
	hit := false
	for _, p := range r.Match {
		if matchPattern(p, c) {
			hit = true
			break
		}
	}
	if !hit || !f.HasImport(r.Imports...) {
		return false
	}
	return r.When == nil || r.When(f, c)
}

// Lookup resolves refs against a call.
func (f *File) Lookup(c *Call, refs []Ref) (Value, bool) {
	for _, r := range refs {
		if v, ok := f.lookup(c, r); ok {
			return v, true
		}
	}
	return Value{}, false
}

func (f *File) lookup(c *Call, r Ref) (Value, bool) {
	if r.Chain != "" {
		var items []Value
		for _, n := range c.Chain() {
			if n.Method != r.Chain {
				continue
			}
			p := n.Positional()
			if !r.All {
				if len(p) > 0 {
					return p[0], true
				}
				continue
			}
			items = append(items, p...)
		}
		if r.All && len(items) > 0 {
			return Value{Kind: List, Items: items}, true
		}
		return Value{}, false
	}
	if r.Key != "" {
		for _, k := range strings.Split(r.Key, "|") {
			for _, a := range c.Args {
				if a.Key == k {
					return a.Val, true
				}
			}
		}
		return Value{}, false
	}
	pos := c.Positional()
	if r.Field != "" {
		var maps []Value
		if r.Pos >= 0 {
			if r.Pos < len(pos) {
				maps = append(maps, pos[r.Pos])
			}
		} else {
			for _, k := range strings.Split(r.Field, "|") {
				for _, a := range c.Args {
					if a.Key == k {
						return a.Val, true
					}
				}
			}
			maps = pos
		}
		for _, m := range maps {
			if m.Kind != Map {
				continue
			}
			for _, k := range strings.Split(r.Field, "|") {
				for _, p := range m.Pairs {
					if p.Key == k {
						return p.Val, true
					}
				}
			}
		}
		return Value{}, false
	}
	if r.Pos >= 0 && r.Pos < len(pos) {
		return pos[r.Pos], true
	}
	return Value{}, false
}

// ListStrings returns the strings in a list value (or the value itself).
func (f *File) ListStrings(v Value) []string {
	var vals []Value
	if v.Kind == List {
		vals = v.Items
	} else {
		vals = []Value{v}
	}
	var out []string
	for _, it := range vals {
		if it.Kind == List {
			out = append(out, f.ListStrings(it)...)
			continue
		}
		s, _ := f.Show(it)
		out = append(out, s)
	}
	return out
}

func (r *Rule) conf() inventory.Confidence {
	if r.Heur {
		return inventory.Heuristic
	}
	return inventory.Declared
}

func (r *Rule) apply(f *File, c *Call) {
	switch r.Do {
	case DoRoute:
		r.route(f, c)
	case DoMetric:
		r.metric(f, c)
	case DoFlag:
		r.flag(f, c)
	case DoGap:
	default:
		r.fact(f, c)
	}
	if r.NeedTimeout != "" && !hasTimeout(f, c) {
		f.Gap("http-client-no-timeout", r.NeedTimeout,
			c.Callee+" is called without a timeout and this client has no default, so a slow upstream can hang it forever.", c.Line)
	}
	if r.Gap != "" {
		f.Gap(r.Gap, r.GapSev, r.GapMsg, c.Line)
	}
}

func (r *Rule) fact(f *File, c *Call) {
	attrs := map[string]string{"call": c.Callee}
	name := r.Label
	if v, ok := f.Lookup(c, r.Name); ok {
		s, dyn := f.Show(v)
		if v.Kind == List && len(v.Items) > 0 {
			s, dyn = strings.Join(f.ListStrings(v), ","), v.Dynamic
		}
		if r.Kind == inventory.KindResilience {
			s, dyn = f.Plain(v), false
		}
		if dyn {
			attrs["dynamic"] = "true"
		}
		if r.URL {
			s = extract.RedactURL(s)
		}
		if s != "" {
			name = s
		}
	}
	if r.URL && r.Kind == inventory.KindDependency && strings.HasPrefix(name, "/") {
		// a path on a client whose base URL is set elsewhere
		return
	}
	if r.NameFmt != "" && name != r.Label {
		name = fmt.Sprintf(r.NameFmt, name)
	}
	if name == "$file" {
		name = f.Path
	}
	if name == "" {
		name = c.Callee
	}
	detail := c.Callee
	if v, ok := f.Lookup(c, r.Detail); ok {
		detail = f.Plain(v)
	}
	if v, ok := f.Lookup(c, r.Default); ok {
		attrs["default"] = f.Plain(v)
	}
	if r.Role != "" {
		attrs["role"] = r.Role
	}
	f.Fact(r.Kind, r.Category, name, detail, c.Line, r.conf(), attrs)
}

var verbs = map[string]string{
	"get": "GET", "post": "POST", "put": "PUT", "delete": "DELETE", "del": "DELETE",
	"patch": "PATCH", "head": "HEAD", "options": "OPTIONS",
}

// verbFromMethod turns MapGet, HttpGet, GetMapping, add_get and get into GET.
func verbFromMethod(m string) string {
	l := strings.ToLower(m)
	for _, p := range []string{"map", "add_", "http", "@"} {
		l = strings.TrimPrefix(l, p)
	}
	l = strings.TrimSuffix(l, "mapping")
	l = strings.TrimSuffix(l, "async")
	return verbs[l]
}

// JoinPath joins a route prefix and path with exactly one slash.
func JoinPath(prefix, p string) string {
	prefix = strings.TrimSpace(prefix)
	p = strings.TrimSpace(p)
	out := strings.TrimRight(prefix, "/")
	if out != "" && strings.Trim(p, "/") == "" {
		// "/" under a prefix is the prefix itself
		p = ""
	}
	if p != "" {
		out += "/" + strings.TrimLeft(p, "/")
	}
	if !strings.HasPrefix(out, "/") && !strings.HasPrefix(out, "{") {
		out = "/" + out
	}
	return out
}

func (r *Rule) route(f *File, c *Call) {
	refs := r.Path
	if refs == nil {
		refs = R(P(0))
	}
	raw := ""
	dyn := false
	if v, ok := f.Lookup(c, refs); ok {
		if v.Kind == List && len(v.Items) > 0 {
			v = v.Items[0]
		}
		if v.Kind == Func {
			// post { ... } in a Ktor route block: the handler, no path
			if c.Prefix == "" && !c.Annotation {
				return
			}
		} else {
			raw, dyn = f.Show(v)
		}
	} else if c.Prefix == "" && !c.Annotation {
		return
	}
	if strings.Contains(raw, "://") || strings.ContainsAny(raw, " \n\t") {
		return
	}
	if !r.Loose && !c.Annotation && c.Prefix == "" && !strings.HasPrefix(raw, "/") && !dyn {
		return
	}
	full := JoinPath(c.Prefix, raw)
	method := r.Method
	if method == "" {
		if v, ok := f.Lookup(c, r.MethodFrom); ok {
			var ms []string
			for _, s := range f.ListStrings(v) {
				// RequestMethod.PUT, HttpMethod.Get, :get
				s = strings.Trim(s, "{}")
				s = strings.ToUpper(s[strings.LastIndex(s, ".")+1:])
				s = strings.TrimPrefix(strings.TrimPrefix(s, ":"), "{")
				if s != "" {
					ms = append(ms, strings.Trim(s, "{}"))
				}
			}
			method = strings.Join(ms, ",")
		} else {
			method = verbFromMethod(c.Method)
		}
		if method == "" {
			method = r.DefMethod
		}
	}
	if method == "*" {
		method = ""
	}
	role := r.Role
	if role == "" || role == "health?" {
		// "health?" means health unless the path says something more exact
		role = extract.RouteRole(full)
		if r.Role == "health?" && role == "api" {
			role = "health"
		}
	}
	attrs := map[string]string{"role": role, "register": c.Callee}
	if method != "" {
		attrs["method"] = method
	}
	conf := r.conf()
	f.Fact(inventory.KindEndpoint, "http", full, strings.TrimSpace(method+" "+full), c.Line, conf, attrs)
}

func metricType(c *Call) string {
	l := strings.ToLower(c.Callee)
	for _, t := range []string{"updowncounter", "counter", "histogram", "gauge", "summary", "timer", "info", "enum"} {
		if strings.Contains(l, t) {
			return t
		}
	}
	return ""
}

func (r *Rule) metric(f *File, c *Call) {
	v, ok := f.Lookup(c, r.Name)
	if !ok {
		return
	}
	name, dyn := f.Show(v)
	if name == "" {
		return
	}
	var parts []string
	for _, refs := range [][]Ref{r.Namespace, r.Subsystem} {
		if pv, ok := f.Lookup(c, refs); ok {
			if s, _ := f.Show(pv); s != "" {
				parts = append(parts, s)
			}
		}
	}
	name = strings.Join(append(parts, name), "_")
	typ := r.MType
	if typ == "" {
		typ = metricType(c)
	}
	attrs := map[string]string{}
	if typ != "" {
		attrs["type"] = typ
	}
	if dyn {
		attrs["dynamic"] = "true"
	}
	if lv, ok := f.Lookup(c, r.Labels); ok {
		ls := f.ListStrings(lv)
		if r.Labels[0].Pairs {
			// tag("k", "v") pairs: keep the keys only
			ls = everyOther(ls)
		}
		attrs["labels"] = strings.Join(ls, ",")
	}
	if uv, ok := f.Lookup(c, r.Unit); ok {
		attrs["unit"] = f.Plain(uv)
	}
	help := ""
	if hv, ok := f.Lookup(c, r.Help); ok {
		help, _ = f.Show(hv)
	}
	cat := r.Category
	if cat == "" {
		cat = "prometheus"
	}
	f.Fact(inventory.KindMetric, cat, name, help, c.Line, r.conf(), attrs)
}

func everyOther(s []string) []string {
	var out []string
	for i := 0; i < len(s); i += 2 {
		out = append(out, s[i])
	}
	return out
}

func (r *Rule) flag(f *File, c *Call) {
	v, ok := f.Lookup(c, r.Name)
	if !ok {
		return
	}
	// Prefer the long form when several names are given ("-p", "--port").
	names := f.ListStrings(v)
	if v.Kind != List {
		names = nil
		for _, p := range c.Positional() {
			if s, ok := f.String(p); ok && strings.HasPrefix(s, "-") {
				names = append(names, s)
			}
		}
		if len(names) == 0 {
			s, _ := f.Show(v)
			names = []string{s}
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	name := strings.TrimLeft(strings.Fields(strings.Split(names[0], ",")[0] + " ")[0], "-")
	if strings.Contains(names[0], "--") {
		// commander style "-p, --port <n>"
		for _, part := range strings.FieldsFunc(names[0], func(r rune) bool { return r == ',' || r == ' ' }) {
			if strings.HasPrefix(part, "--") {
				name = strings.TrimLeft(part, "-")
			}
		}
	}
	if name == "" {
		return
	}
	attrs := map[string]string{}
	if dv, ok := f.Lookup(c, r.Default); ok {
		attrs["default"] = f.Plain(dv)
	}
	detail := ""
	if hv, ok := f.Lookup(c, r.Detail); ok {
		detail, _ = f.Show(hv)
	}
	if ev, ok := f.Lookup(c, r.EnvVar); ok {
		if env, ok := f.String(ev); ok && env != "" {
			attrs["envar"] = env
			f.Fact(inventory.KindConfig, "env", env, "env var for --"+name, c.Line, inventory.Declared, nil)
		}
	}
	f.Fact(inventory.KindConfig, "flag", name, detail, c.Line, r.conf(), attrs)
}

// libFacts reports known libraries at their import. Dependency and
// resilience libraries are left out when a call in the same file already
// produced a fact of that category, since the call site says more.
func (f *File) libFacts() {
	if len(f.Lang.Libs) == 0 {
		return
	}
	have := map[string]bool{}
	for _, fc := range f.res.Facts {
		have[string(fc.Kind)+"|"+fc.Category] = true
	}
	for _, im := range f.Imports {
		best := -1
		for i, l := range f.Lang.Libs {
			if underPrefix(im.Path, l.Prefix) && (best < 0 || len(l.Prefix) > len(f.Lang.Libs[best].Prefix)) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		l := f.Lang.Libs[best]
		if (l.Kind == inventory.KindDependency || l.Kind == inventory.KindResilience) && have[string(l.Kind)+"|"+l.Category] {
			continue
		}
		f.Fact(l.Kind, l.Category, l.Label, im.Path, im.Line, inventory.Declared, map[string]string{"source": "import"})
	}
}

func (f *File) accessFacts() {
	for _, a := range f.Accesses {
		for _, b := range f.Lang.EnvBases {
			if a.Base == b {
				var attrs map[string]string
				if a.Default != "" {
					attrs = map[string]string{"default": a.Default}
				}
				f.Fact(inventory.KindConfig, "env", a.Key, a.Base, a.Line, inventory.Declared, attrs)
			}
		}
	}
}

func (r *Rule) ruleKind() inventory.Kind {
	switch r.Do {
	case DoRoute:
		return inventory.KindEndpoint
	case DoMetric:
		return inventory.KindMetric
	case DoFlag:
		return inventory.KindConfig
	}
	return r.Kind
}

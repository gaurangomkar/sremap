package syntax

import "github.com/gaurangomkar/sremap/internal/inventory"

// Helpers for writing rule tables. Each returns a copy, so they chain:
//
//	Dep("http", "requests", "requests.get").N(P(0), K("url")).U().NeedTO(inventory.Medium)

// Dep is an outbound dependency.
func Dep(cat, label string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindDependency, Category: cat, Label: label}
}

// Res is a timeout, retry or circuit breaker.
func Res(cat, label string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindResilience, Category: cat, Label: label}
}

// Env is an environment variable read, named by the first argument.
func Env(match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindConfig, Category: "env", Name: R(P(0))}
}

// Cfg is a config fact of the given category (config-key, feature-flag).
func Cfg(cat string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindConfig, Category: cat, Name: R(P(0))}
}

// Lis is a place the service listens.
func Lis(cat, label string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindListener, Category: cat, Label: label}
}

// Ent marks the file as an entrypoint (an app object or main function).
func Ent(cat string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindEntrypoint, Category: cat, Label: "$file"}
}

// Ep is a fixed endpoint, such as a metrics handler or health service.
func Ep(cat, label, role string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindEndpoint, Category: cat, Label: label, Role: role}
}

// Tel is a logging or tracing fact.
func Tel(cat, label string, match ...string) Rule {
	return Rule{Match: match, Kind: inventory.KindTelemetry, Category: cat, Label: label}
}

// Gap only reports a gap when the call matches.
func Gap(rule string, s inventory.Severity, msg string, match ...string) Rule {
	return Rule{Match: match, Do: DoGap, Gap: rule, GapSev: s, GapMsg: msg}
}

// Route is an HTTP route; the path is the first argument unless At says otherwise.
func Route(match ...string) Rule { return Rule{Match: match, Do: DoRoute} }

// Metric is a metric registration, named by the first argument unless N says otherwise.
func Metric(cat string, match ...string) Rule {
	return Rule{Match: match, Do: DoMetric, Category: cat, Name: R(P(0))}
}

// Flag is a command line flag, named by the first argument unless N says otherwise.
func Flag(match ...string) Rule { return Rule{Match: match, Do: DoFlag, Name: R(P(0))} }

func (r Rule) N(refs ...Ref) Rule                 { r.Name = refs; return r }
func (r Rule) I(imports ...string) Rule           { r.Imports = imports; return r }
func (r Rule) U() Rule                            { r.URL = true; return r }
func (r Rule) H() Rule                            { r.Heur = true; return r }
func (r Rule) Ann() Rule                          { r.Annotation = 1; return r }
func (r Rule) NoAnn() Rule                        { r.Annotation = -1; return r }
func (r Rule) OnlyNew() Rule                      { r.New = 1; return r }
func (r Rule) Def(refs ...Ref) Rule               { r.Default = refs; return r }
func (r Rule) Det(refs ...Ref) Rule               { r.Detail = refs; return r }
func (r Rule) Fmt(format string) Rule             { r.NameFmt = format; return r }
func (r Rule) If(fn func(*File, *Call) bool) Rule { r.When = fn; return r }
func (r Rule) NeedTO(s inventory.Severity) Rule   { r.NeedTimeout = s; return r }
func (r Rule) WithGap(rule string, s inventory.Severity, msg string) Rule {
	r.Gap, r.GapSev, r.GapMsg = rule, s, msg
	return r
}
func (r Rule) At(refs ...Ref) Rule       { r.Path = refs; return r }
func (r Rule) Verb(m string) Rule        { r.Method = m; return r }
func (r Rule) VerbFrom(refs ...Ref) Rule { r.MethodFrom = refs; return r }
func (r Rule) DefVerb(m string) Rule     { r.DefMethod = m; return r }
func (r Rule) LooseP() Rule              { r.Loose = true; return r }
func (r Rule) RoleIs(role string) Rule   { r.Role = role; return r }
func (r Rule) HelpAt(refs ...Ref) Rule   { r.Help = refs; return r }
func (r Rule) LabelsAt(refs ...Ref) Rule { r.Labels = refs; return r }
func (r Rule) NSAt(refs ...Ref) Rule     { r.Namespace = refs; return r }
func (r Rule) SubAt(refs ...Ref) Rule    { r.Subsystem = refs; return r }
func (r Rule) UnitAt(refs ...Ref) Rule   { r.Unit = refs; return r }
func (r Rule) Type(t string) Rule        { r.MType = t; return r }
func (r Rule) EnvAt(refs ...Ref) Rule    { r.EnvVar = refs; return r }

// HasArg is a When helper: the call has a named argument k.
func HasArg(keys ...string) func(*File, *Call) bool {
	return func(_ *File, c *Call) bool {
		for _, a := range c.Args {
			for _, k := range keys {
				if a.Key == k {
					return true
				}
			}
		}
		return false
	}
}

// ArgTrue is a When helper: the named argument k is the literal true.
func ArgTrue(k string) func(*File, *Call) bool {
	return func(_ *File, c *Call) bool {
		for _, a := range c.Args {
			if a.Key == k && a.Val.Kind == Bool && a.Val.Str == "true" {
				return true
			}
		}
		return false
	}
}

// L is a Lib entry.
func L(prefix string, k inventory.Kind, cat, label string) Lib {
	return Lib{Prefix: prefix, Kind: k, Category: cat, Label: label}
}

// And is true when every condition is.
func And(ws ...func(*File, *Call) bool) func(*File, *Call) bool {
	return func(f *File, c *Call) bool {
		for _, w := range ws {
			if !w(f, c) {
				return false
			}
		}
		return true
	}
}

// Not negates a condition.
func Not(w func(*File, *Call) bool) func(*File, *Call) bool {
	return func(f *File, c *Call) bool { return !w(f, c) }
}

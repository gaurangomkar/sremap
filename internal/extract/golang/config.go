package golang

import (
	"go/ast"
	"reflect"
	"strconv"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// flagFuncs are the stdlib flag / pflag definers. Var variants take a pointer
// first; P variants take a shorthand after the name.
var flagFuncs = map[string]bool{}

func init() {
	for _, t := range []string{"String", "Int", "Int64", "Uint", "Uint64", "Bool", "Float64", "Duration", "StringSlice", "StringArray", "IntSlice", "StringToString", "Float32", "Int32"} {
		flagFuncs[t] = true
		flagFuncs[t+"Var"] = true
		flagFuncs[t+"P"] = true
		flagFuncs[t+"VarP"] = true
	}
	flagFuncs["Func"] = true
	flagFuncs["TextVar"] = true
}

var viperGetters = map[string]bool{
	"Get": true, "GetString": true, "GetInt": true, "GetInt64": true, "GetBool": true,
	"GetDuration": true, "GetFloat64": true, "GetStringSlice": true, "GetStringMap": true,
	"GetStringMapString": true, "IsSet": true, "SetDefault": true, "BindEnv": true, "GetUint": true,
}

var featureFlagMethods = map[string]bool{
	// OpenFeature
	"BooleanValue": true, "StringValue": true, "IntValue": true, "FloatValue": true, "ObjectValue": true,
	"BooleanValueDetails": true, "StringValueDetails": true,
	// LaunchDarkly
	"BoolVariation": true, "StringVariation": true, "IntVariation": true, "Float64Variation": true, "JSONVariation": true,
	"BoolVariationDetail": true,
	// Unleash, Flagsmith
	"IsEnabled": true, "IsFeatureEnabled": true, "GetFeatureValue": true,
}

func (fc *fileCtx) configCall(c *ast.CallExpr, stack []ast.Node) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	p, fn, isPkg := fc.pkgRef(c.Fun)
	m := sel.Sel.Name

	// environment variables
	if isPkg && (p == "os" || p == "syscall") && (fn == "Getenv" || fn == "LookupEnv") && len(c.Args) == 1 {
		fc.add(inventory.KindConfig, "env", fc.valueOrText(c.Args[0]), p+"."+fn, c, inventory.Declared, nil)
		return
	}

	// stdlib flag and pflag, as package calls or FlagSet methods
	if flagFuncs[m] {
		pkgFlag := isPkg && (p == "flag" || p == "github.com/spf13/pflag")
		methodFlag := !isPkg && fc.hasImportPrefix("flag", "github.com/spf13/pflag", "github.com/spf13/cobra")
		if pkgFlag || methodFlag {
			fc.flagDef(c, m, pkgFlag)
			return
		}
	}

	// kingpin: kingpin.Flag("name", "help").Default("x").Envar("X").Duration()
	if m == "Flag" && len(c.Args) == 2 && fc.hasImportPrefix("github.com/alecthomas/kingpin", "gopkg.in/alecthomas/kingpin.v2") {
		fc.kingpinFlag(c, stack, isPkg)
		return
	}

	// viper keys
	if isPkg && p == "github.com/spf13/viper" && viperGetters[fn] && len(c.Args) >= 1 {
		fc.add(inventory.KindConfig, "config-key", fc.valueOrText(c.Args[0]), "viper."+fn, c, inventory.Declared, nil)
		if fn == "BindEnv" && len(c.Args) >= 2 {
			fc.add(inventory.KindConfig, "env", fc.valueOrText(c.Args[1]), "viper.BindEnv", c, inventory.Declared, nil)
		}
		return
	}

	// feature flags, matched by method name when a flag SDK is imported
	if featureFlagMethods[m] && fc.hasImportPrefix("github.com/open-feature/go-sdk", "github.com/launchdarkly/go-server-sdk",
		"gopkg.in/launchdarkly/go-server-sdk.v5", "github.com/Unleash/unleash-client-go", "github.com/flagsmith/flagsmith-go-client") {
		for _, a := range c.Args {
			if v, ok := fc.strValue(a); ok {
				fc.add(inventory.KindConfig, "feature-flag", v, m, c, inventory.Heuristic, nil)
				return
			}
		}
	}
}

func (fc *fileCtx) flagDef(c *ast.CallExpr, m string, declared bool) {
	args := c.Args
	if strings.Contains(m, "Var") {
		if len(args) == 0 {
			return
		}
		args = args[1:] // drop the pointer
	}
	if len(args) == 0 {
		return
	}
	name := fc.valueOrText(args[0])
	rest := args[1:]
	attrs := map[string]string{}
	if strings.HasSuffix(m, "P") && len(rest) > 0 {
		if s, ok := fc.strValue(rest[0]); ok && s != "" {
			attrs["short"] = s
		}
		rest = rest[1:]
	}
	detail := ""
	if m != "Func" && len(rest) >= 2 {
		attrs["default"] = fc.text(rest[0])
		detail = fc.valueOrText(rest[1])
	} else if len(rest) >= 1 {
		detail = fc.valueOrText(rest[0])
	}
	attrs["type"] = strings.TrimSuffix(strings.TrimSuffix(m, "P"), "Var")
	conf := inventory.Declared
	if !declared {
		conf = inventory.Heuristic
	}
	fc.add(inventory.KindConfig, "flag", name, detail, c, conf, attrs)
}

func (fc *fileCtx) kingpinFlag(c *ast.CallExpr, stack []ast.Node, declared bool) {
	name := fc.valueOrText(c.Args[0])
	help := fc.valueOrText(c.Args[1])
	attrs := map[string]string{}
	for _, outer := range chain(c, stack) {
		switch mm := methodName(outer); mm {
		case "Default":
			var ds []string
			for _, a := range outer.Args {
				ds = append(ds, fc.valueOrText(a))
			}
			attrs["default"] = strings.Join(ds, ",")
		case "Envar":
			if len(outer.Args) == 1 {
				env := fc.valueOrText(outer.Args[0])
				attrs["envar"] = env
				fc.add(inventory.KindConfig, "env", env, "kingpin Envar for --"+name, outer, inventory.Declared, nil)
			}
		case "Required":
			attrs["required"] = "true"
		case "Short":
			if len(outer.Args) == 1 {
				attrs["short"] = fc.text(outer.Args[0])
			}
		case "Hidden":
			attrs["hidden"] = "true"
		case "PlaceHolder", "Action", "PreAction", "Enum", "Envars":
		default:
			attrs["type"] = mm
		}
	}
	conf := inventory.Declared
	if !declared {
		conf = inventory.Heuristic
	}
	fc.add(inventory.KindConfig, "flag", name, help, c, conf, attrs)
}

// structTags reports env vars declared through struct tags, as used by
// envconfig, caarlos0/env and cleanenv.
func (fc *fileCtx) structTags(st *ast.StructType) {
	if st.Fields == nil {
		return
	}
	for _, f := range st.Fields.List {
		if f.Tag == nil {
			continue
		}
		raw, err := strconv.Unquote(f.Tag.Value)
		if err != nil {
			continue
		}
		tag := reflect.StructTag(raw)
		for _, key := range []string{"env", "envconfig"} {
			v, ok := tag.Lookup(key)
			if !ok {
				continue
			}
			parts := strings.Split(v, ",")
			name := parts[0]
			if name == "" || name == "-" {
				continue
			}
			attrs := map[string]string{"source": "struct tag " + key}
			for _, opt := range parts[1:] {
				if opt == "required" || opt == "notEmpty" {
					attrs["required"] = "true"
				}
			}
			if d, ok := tag.Lookup("envDefault"); ok {
				attrs["default"] = d
			} else if d, ok := tag.Lookup("default"); ok {
				attrs["default"] = d
			}
			if r, ok := tag.Lookup("required"); ok && r == "true" {
				attrs["required"] = "true"
			}
			fc.add(inventory.KindConfig, "env", name, "struct tag", f, inventory.Declared, attrs)
		}
	}
}

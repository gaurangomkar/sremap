package golang

import (
	"go/ast"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

const promPkg = "github.com/prometheus/client_golang/prometheus"

var promConstructors = map[string]string{
	"NewCounter": "counter", "NewCounterVec": "counter", "NewCounterFunc": "counter",
	"NewGauge": "gauge", "NewGaugeVec": "gauge", "NewGaugeFunc": "gauge",
	"NewHistogram": "histogram", "NewHistogramVec": "histogram",
	"NewSummary": "summary", "NewSummaryVec": "summary",
	"NewUntypedFunc": "untyped",
}

var otelInstruments = map[string]string{}

func init() {
	for _, num := range []string{"Int64", "Float64"} {
		otelInstruments[num+"Counter"] = "counter"
		otelInstruments[num+"UpDownCounter"] = "updowncounter"
		otelInstruments[num+"Histogram"] = "histogram"
		otelInstruments[num+"Gauge"] = "gauge"
		otelInstruments[num+"ObservableCounter"] = "counter"
		otelInstruments[num+"ObservableUpDownCounter"] = "updowncounter"
		otelInstruments[num+"ObservableGauge"] = "gauge"
	}
}

func (fc *fileCtx) metricCall(c *ast.CallExpr) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	m := sel.Sel.Name
	p, fn, isPkg := fc.pkgRef(c.Fun)

	// Prometheus constructors: prometheus.NewCounterVec(prometheus.CounterOpts{...}, labels)
	// and promauto.With(reg).NewCounterVec(...). We key on the Opts literal so
	// any receiver works.
	if typ, ok := promConstructors[m]; ok && len(c.Args) > 0 {
		if cl, ok := compositeOf(c.Args[0]); ok {
			if op, _, ok := fc.pkgRef(cl.Type); ok && op == promPkg {
				fc.promMetric(c, cl, typ)
				return
			}
		}
	}

	// prometheus.NewDesc("name", "help", labels, constLabels), used by custom collectors.
	if isPkg && p == promPkg && fn == "NewDesc" && len(c.Args) >= 2 {
		attrs := map[string]string{"type": "collector"}
		if len(c.Args) >= 3 {
			if l := fc.labels(c.Args[2]); l != "" {
				attrs["labels"] = l
			}
		}
		fc.add(inventory.KindMetric, "prometheus", fc.metricName(c.Args[0]), fc.valueOrText(c.Args[1]), c, inventory.Declared, attrs)
		return
	}

	// promhttp handlers expose the metrics endpoint.
	if isPkg && p == promPkg+"/promhttp" && (fn == "Handler" || fn == "HandlerFor" || fn == "InstrumentMetricHandler") {
		fc.add(inventory.KindEndpoint, "metrics", "promhttp."+fn, "Prometheus metrics handler", c, inventory.Declared, map[string]string{"role": "metrics"})
		return
	}

	// expvar
	if isPkg && p == "expvar" && strings.HasPrefix(fn, "New") && len(c.Args) == 1 {
		fc.add(inventory.KindMetric, "expvar", fc.valueOrText(c.Args[0]), "expvar."+fn, c, inventory.Declared, map[string]string{"type": strings.ToLower(strings.TrimPrefix(fn, "New"))})
		return
	}

	// OpenTelemetry instruments: meter.Int64Counter("name", metric.WithDescription("..."))
	if typ, ok := otelInstruments[m]; ok && len(c.Args) > 0 && fc.hasImportPrefix("go.opentelemetry.io/otel") {
		name, ok := fc.strValue(c.Args[0])
		if !ok {
			return
		}
		attrs := map[string]string{"type": typ}
		desc := ""
		for _, a := range c.Args[1:] {
			if ac, ok := a.(*ast.CallExpr); ok {
				if _, afn, ok := fc.pkgRef(ac.Fun); ok && len(ac.Args) == 1 {
					switch afn {
					case "WithDescription":
						desc = fc.valueOrText(ac.Args[0])
					case "WithUnit":
						attrs["unit"] = fc.valueOrText(ac.Args[0])
					}
				}
			}
		}
		fc.add(inventory.KindMetric, "otel", name, desc, c, inventory.Declared, attrs)
	}
}

func (fc *fileCtx) promMetric(c *ast.CallExpr, opts *ast.CompositeLit, typ string) {
	fs := fields(opts)
	var parts []string
	for _, k := range []string{"Namespace", "Subsystem", "Name"} {
		v, ok := fs[k]
		if !ok {
			continue
		}
		s := fc.valueOrText(v)
		if s != "" {
			parts = append(parts, s)
		}
	}
	name := strings.Join(parts, "_")
	if name == "" {
		// Empty Opts are used for no-op metrics that are never registered.
		return
	}
	attrs := map[string]string{"type": typ}
	if len(c.Args) > 1 {
		if l := fc.labels(c.Args[1]); l != "" {
			attrs["labels"] = l
		}
	}
	if b, ok := fs["Buckets"]; ok {
		attrs["buckets"] = fc.text(b)
	}
	help := ""
	if h, ok := fs["Help"]; ok {
		help = fc.concatText(h)
	}
	fc.add(inventory.KindMetric, "prometheus", name, help, c, inventory.Declared, attrs)
}

// metricName resolves a literal, a constant or prometheus.BuildFQName(...).
func (fc *fileCtx) metricName(e ast.Expr) string {
	if c, ok := e.(*ast.CallExpr); ok {
		if p, fn, ok := fc.pkgRef(c.Fun); ok && p == promPkg && fn == "BuildFQName" {
			var parts []string
			for _, a := range c.Args {
				if s := fc.valueOrText(a); s != "" {
					parts = append(parts, s)
				}
			}
			return strings.Join(parts, "_")
		}
	}
	return fc.concatText(e)
}

func (fc *fileCtx) labels(e ast.Expr) string {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
			return ""
		}
		return "{" + fc.text(e) + "}"
	}
	var ls []string
	for _, el := range cl.Elts {
		ls = append(ls, fc.valueOrText(el))
	}
	return strings.Join(ls, ",")
}

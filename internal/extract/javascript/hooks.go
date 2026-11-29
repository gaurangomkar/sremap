package javascript

import (
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var hooks = []func(*syntax.File){awsClients, envSchemas, tlsEnv}

// awsClients reports AWS SDK clients: new S3Client() from @aws-sdk/client-s3
// and new AWS.S3() from aws-sdk.
func awsClients(f *syntax.File) {
	for _, c := range f.Calls {
		if !c.New {
			continue
		}
		var svc string
		switch {
		case strings.HasPrefix(c.Callee, "@aws-sdk/client-"):
			mod, cls, _ := strings.Cut(strings.TrimPrefix(c.Callee, "@aws-sdk/client-"), ".")
			if !strings.HasSuffix(cls, "Client") {
				continue
			}
			svc = mod
		case strings.HasPrefix(c.Callee, "aws-sdk."):
			svc = strings.ToLower(strings.TrimPrefix(c.Callee, "aws-sdk."))
			if svc == "config" || strings.Contains(svc, ".") {
				continue
			}
		default:
			continue
		}
		f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+svc, c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
	}
}

// envSchemas reports the keys of envalid cleanEnv(process.env, {...}) and
// t3-env createEnv({ server: {...} }) as env vars.
func envSchemas(f *syntax.File) {
	for _, c := range f.Calls {
		var schemas []syntax.Value
		p := c.Positional()
		switch {
		case strings.HasSuffix(c.Callee, "envalid.cleanEnv") && len(p) >= 2:
			schemas = append(schemas, p[1])
		case strings.HasPrefix(c.Callee, "@t3-oss/env-") && c.Method == "createEnv" && len(p) >= 1 && p[0].Kind == syntax.Map:
			for _, pr := range p[0].Pairs {
				if pr.Key == "server" || pr.Key == "client" || pr.Key == "shared" {
					schemas = append(schemas, pr.Val)
				}
			}
		default:
			continue
		}
		for _, s := range schemas {
			if s.Kind != syntax.Map {
				continue
			}
			for _, pr := range s.Pairs {
				attrs := map[string]string{"source": c.Callee}
				if pr.Val.Kind == syntax.CallV && pr.Val.Call != nil {
					if v, ok := f.Lookup(pr.Val.Call, syntax.R(syntax.F(0, "default"))); ok {
						attrs["default"] = f.Plain(v)
					}
				}
				line := c.Line
				if pr.Val.Node != nil {
					line = f.Line(pr.Val.Node)
				}
				f.Fact(inventory.KindConfig, "env", pr.Key, "env schema", line, inventory.Declared, attrs)
			}
		}
	}
}

// tlsEnv flags process.env.NODE_TLS_REJECT_UNAUTHORIZED = "0", which turns
// off certificate checks for the whole process.
func tlsEnv(f *syntax.File) {
	for _, a := range f.Assigns {
		if a.Member != "NODE_TLS_REJECT_UNAUTHORIZED" {
			continue
		}
		if s, ok := f.String(a.Val); (ok && s == "0") || (a.Val.Kind == syntax.Num && a.Val.Str == "0") {
			f.Gap("tls-verify-disabled", inventory.Medium, "NODE_TLS_REJECT_UNAUTHORIZED=0 turns off certificate checks for every connection this process makes.", a.Line)
		}
	}
}

package syntax

import (
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// The checks in this file run on every language. They look for things
// that are spelled the same way almost everywhere: a "timeout" option, a
// "retries" option, a client method called with a URL literal, TLS checks
// turned off. Facts found here are marked heuristic.

func norm(k string) string {
	k = strings.ToLower(k)
	k = keyNorm.Replace(k)
	return strings.TrimPrefix(k, "@")
}

// keyNorm is built once: strings.NewReplacer per call was a tenth of
// the CPU time on large repos.
var keyNorm = strings.NewReplacer("_", "", "-", "", ".", "", ":", "")

// isTimeoutKey matches timeout, connect_timeout, readTimeoutMs,
// socketTimeoutMS, open_timeout and so on.
func isTimeoutKey(k string) bool {
	n := norm(k)
	if strings.HasPrefix(n, "on") || strings.HasPrefix(n, "is") || strings.HasPrefix(n, "get") || strings.Contains(n, "retry") || strings.Contains(n, "error") || strings.Contains(n, "exception") {
		return false
	}
	return strings.Contains(n, "timeout") || n == "deadline"
}

var notTimeoutMethods = map[string]bool{
	"settimeout": true, "cleartimeout": true, "timeoutexception": true,
	"timeouterror": true, "withouttimeout": true,
}

func isTimeoutMethod(f *File, c *Call) bool {
	n := norm(c.Method)
	if notTimeoutMethods[n] {
		// setTimeout is a timer in JS, but conn.setTimeout(5000) elsewhere
		// is a real timeout.
		js := f.Lang.ID == "javascript" || f.Lang.ID == "typescript"
		if n != "settimeout" || js || !strings.Contains(c.Callee, ".") {
			return false
		}
	}
	return isTimeoutKey(c.Method) && len(c.Args) > 0
}

var retryKeys = map[string]bool{
	"maxretries": true, "retries": true, "maxattempts": true, "retrycount": true,
	"retrylimit": true, "maxretriesperrequest": true, "retryattempts": true,
	"numretries": true, "retry": true, "maxretryattempts": true, "retrytimes": true,
	"maxtries": true, "attempts": false,
}

var retryMethods = map[string]bool{
	"retry": true, "withretry": true, "withretries": true, "retrywhen": true, "retryon": true,
	"addretry": true, "waitandretry": true, "waitandretryasync": true, "retryasync": true,
	"retryforever": true, "retryforeverasync": true, "maxretries": true, "maxattempts": true,
	"setmaxretries": true, "setmaxattempts": true, "retryonconnectionfailure": true,
	"addstandardresiliencehandler": true, "addresiliencehandler": true, "withmaxretries": true,
	"retrybackoff": true, "retryoptions": false,
}

var breakerMethods = map[string]bool{
	"circuitbreaker": true, "circuitbreakerasync": true, "advancedcircuitbreaker": true,
	"advancedcircuitbreakerasync": true, "addcircuitbreaker": true, "withcircuitbreaker": true,
}

var urlMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true,
	"options": true, "request": true, "fetch": true, "urlopen": true, "send": true,
	"getforobject": true, "getforentity": true, "postforobject": true, "postforentity": true,
	"exchange": true, "getasync": true, "postasync": true, "putasync": true, "deleteasync": true,
	"patchasync": true, "sendasync": true, "getstringasync": true, "getfromjsonasync": true,
	"postasjsonasync": true, "putasjsonasync": true, "getbytearrayasync": true, "getstreamasync": true,
	"create": true, "baseurl": true, "uri": true, "url": true, "newrequest": true, "open": true,
	"fromstatic": true, "connect": true, "getjson": true, "postjson": true,
}

var baseURLKeys = map[string]bool{"baseurl": true, "baseuri": true, "baseaddress": true, "serverurl": true, "apiurl": true, "endpointurl": true}

// tlsKeys turn TLS checks off when set to false.
var tlsKeys = map[string]bool{
	"verify": true, "sslverify": true, "verifyssl": true, "rejectunauthorized": true,
	"verifycerts": true, "verifycert": true, "checkhostname": true, "verifypeer": true,
	"sslverifypeer": true, "verifyhostname": true,
}

// tlsOnKeys turn TLS checks off when set to true.
var tlsOnKeys = map[string]bool{"insecureskipverify": true, "insecure": true, "trustall": true, "dangeracceptinvalidcerts": true, "dangeracceptinvalidhostnames": true, "skiptlsverify": true}

func isOff(v Value) bool {
	switch v.Kind {
	case Null:
		return true
	case Bool:
		return v.Str == "false"
	case Num:
		return strings.Trim(v.Str, "0.") == ""
	}
	return false
}

func isFalse(v Value) bool { return v.Kind == Bool && v.Str == "false" }
func isTrue(v Value) bool  { return v.Kind == Bool && v.Str == "true" }

func looksURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// hasTimeout reports whether a call passes a timeout or sets one later in
// its chain.
func hasTimeout(f *File, c *Call) bool {
	var walk func(args []Arg, depth int) bool
	walk = func(args []Arg, depth int) bool {
		for _, a := range args {
			if a.Key != "" && isTimeoutKey(a.Key) && !isOff(a.Val) {
				return true
			}
			if depth < 3 {
				if a.Val.Kind == Map && walk(a.Val.Pairs, depth+1) {
					return true
				}
				if a.Val.Kind == CallV && a.Val.Call != nil && (isTimeoutMethod(f, a.Val.Call) || walk(a.Val.Call.Args, depth+1)) {
					return true
				}
			}
		}
		return false
	}
	if walk(c.Args, 0) {
		return true
	}
	for _, n := range c.Chain() {
		if isTimeoutMethod(f, n) {
			return true
		}
	}
	return false
}

func (f *File) matchedKind(c *Call, k inventory.Kind) bool {
	ms, ok := f.matched[c]
	if !ok && c.Node != nil {
		// values hold their own copy of a call; find the recorded one
		if rc, found := f.byRange[[2]uint32{c.Node.StartByte(), c.Node.EndByte()}]; found {
			ms = f.matched[rc]
		}
	}
	for _, m := range ms {
		if m == k {
			return true
		}
	}
	return false
}

const tlsMsg = "TLS certificate checks are turned off here, so the connection can be intercepted. Fine in a test, risky anywhere else."

func (f *File) generic() {
	h := inventory.Heuristic
	for _, c := range f.Calls {
		if c.Annotation {
			continue
		}
		// options passed to the call, including nested option maps
		var walk func(args []Arg, depth int)
		walk = func(args []Arg, depth int) {
			for _, a := range args {
				if a.Key != "" {
					f.genericKey(c, a.Key, a.Val, f.Describe(c)+" "+a.Key)
				}
				if a.Val.Kind == Map && depth < 3 {
					walk(a.Val.Pairs, depth+1)
				}
			}
		}
		walk(c.Args, 0)

		n := norm(c.Method)
		switch {
		case isTimeoutMethod(f, c) && !f.matchedKind(c, inventory.KindResilience):
			if p := c.Positional(); len(p) > 0 {
				f.Fact(inventory.KindResilience, "timeout", Short(f.Plain(p[0])), f.Describe(c), c.Line, h, nil)
			}
		case retryMethods[n] && !f.matchedKind(c, inventory.KindResilience):
			name := c.Method
			if p := c.Positional(); len(p) > 0 {
				name = Short(f.Plain(p[0]))
			}
			f.Fact(inventory.KindResilience, "retry", name, f.Describe(c), c.Line, h, nil)
		case breakerMethods[n] && !f.matchedKind(c, inventory.KindResilience):
			f.Fact(inventory.KindResilience, "circuit-breaker", c.Method, f.Describe(c), c.Line, h, nil)
		case tlsOnKeys[n]:
			if p := c.Positional(); len(p) > 0 && isTrue(p[0]) {
				f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, c.Line)
			}
		}

		// a client method called with a URL literal
		if urlMethods[n] && !f.matchedKind(c, inventory.KindDependency) && !f.matchedKind(c, inventory.KindEndpoint) && !f.matchedKind(c, inventory.KindConfig) {
			for i, p := range c.Positional() {
				if i > 1 {
					break
				}
				if s, ok := f.String(p); ok && looksURL(s) {
					f.Fact(inventory.KindDependency, "http", extract.RedactURL(s), c.Callee, c.Line, h, map[string]string{"call": c.Callee})
					break
				}
			}
		}
	}
	for _, a := range f.Assigns {
		f.genericKey(nil, a.Member, a.Val, a.Target)
	}
}

// genericKey looks at one named option or assigned member.
func (f *File) genericKey(c *Call, key string, v Value, detail string) {
	h := inventory.Heuristic
	n := norm(key)
	matched := func(k inventory.Kind) bool {
		if v.Kind == CallV && v.Call != nil && f.matchedKind(v.Call, k) {
			// timeout=httpx.Timeout(3) is already reported for the inner call
			return true
		}
		return c != nil && f.matchedKind(c, k)
	}
	line := 0
	if c != nil {
		line = c.Line
	} else {
		line = f.Line(v.Node)
	}
	if v.Node != nil {
		line = f.Line(v.Node)
	}
	switch {
	case isTimeoutKey(key) && !isOff(v) && v.Kind != Map && v.Kind != List:
		if !matched(inventory.KindResilience) {
			f.Fact(inventory.KindResilience, "timeout", Short(f.Plain(v)), detail, line, h, map[string]string{"field": key})
		}
	case retryKeys[n] && !isOff(v) && !isFalse(v) && v.Kind != Map:
		if !matched(inventory.KindResilience) {
			f.Fact(inventory.KindResilience, "retry", Short(f.Plain(v)), detail, line, h, map[string]string{"field": key})
		}
	case baseURLKeys[n]:
		if matched(inventory.KindDependency) {
			return
		}
		if s, ok := f.String(v); ok {
			if looksURL(s) {
				f.Fact(inventory.KindDependency, "http", extract.RedactURL(s), detail, line, h, map[string]string{"field": key})
			}
		} else if v.Kind != Null {
			f.Fact(inventory.KindDependency, "http", "{"+v.Text+"}", detail, line, h, map[string]string{"field": key, "dynamic": "true"})
		}
	case tlsKeys[n] && isFalse(v), tlsOnKeys[n] && isTrue(v):
		f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, line)
	case strings.Contains(v.Text, "VERIFY_NONE") || strings.Contains(v.Text, "CERT_NONE"):
		f.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, line)
	}
}

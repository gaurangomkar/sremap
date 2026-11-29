package extract

import (
	"net/url"
	"regexp"
	"strings"
)

// Helpers shared by every extractor, so a health route or a URL with a
// password in it is treated the same way whatever language it came from.

var roles = []struct {
	role string
	re   *regexp.Regexp
}{
	{"readiness", regexp.MustCompile(`(?i)(readyz|readiness|/-/ready|/ready\b)`)},
	{"liveness", regexp.MustCompile(`(?i)(livez|liveness|/alive\b|/live\b|/-/healthy)`)},
	{"health", regexp.MustCompile(`(?i)(healthz|/health\b|/healthcheck|/health-check|/ping\b|^/up$)`)},
	{"metrics", regexp.MustCompile(`(?i)(/metrics\b|/prometheus\b)`)},
	{"debug", regexp.MustCompile(`(?i)/debug/`)},
	{"reload", regexp.MustCompile(`(?i)/-/reload\b`)},
}

// RouteRole guesses what an HTTP route is for from its path: health,
// liveness, readiness, metrics, debug, reload or api.
func RouteRole(path string) string {
	for _, r := range roles {
		if r.re.MatchString(path) {
			return r.role
		}
	}
	return "api"
}

// RedactURL hides any user or password in a URL. Strings that are not
// URLs come back unchanged.
func RedactURL(s string) string {
	if !strings.Contains(s, "://") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	u.User = url.User("REDACTED")
	return u.String()
}

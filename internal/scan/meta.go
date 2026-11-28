package scan

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// serviceName is the last element of the go.mod module path, or the
// directory name.
func serviceName(root string) string {
	if f, err := os.Open(filepath.Join(root, "go.mod")); err == nil {
		defer func() { _ = f.Close() }()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if mod, ok := strings.CutPrefix(line, "module "); ok {
				mod = strings.Trim(strings.TrimSpace(mod), `"`)
				parts := strings.Split(mod, "/")
				name := parts[len(parts)-1]
				if len(parts) > 1 && len(name) >= 2 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
					name = parts[len(parts)-2]
				}
				return name
			}
		}
	}
	return filepath.Base(root)
}

// gitInfo reads the origin URL and HEAD commit straight from .git so we do
// not need git installed. Either value may be empty.
func gitInfo(root string) (repoURL, commit string) {
	gitDir := filepath.Join(root, ".git")
	if b, err := os.ReadFile(filepath.Join(gitDir, "config")); err == nil {
		repoURL = originURL(string(b))
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return repoURL, ""
	}
	h := strings.TrimSpace(string(head))
	ref, ok := strings.CutPrefix(h, "ref: ")
	if !ok {
		return repoURL, h
	}
	if b, err := os.ReadFile(filepath.Join(gitDir, filepath.FromSlash(ref))); err == nil {
		return repoURL, strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(gitDir, "packed-refs")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[1] == ref {
				return repoURL, f[0]
			}
		}
	}
	return repoURL, ""
}

func originURL(cfg string) string {
	in := false
	for _, line := range strings.Split(cfg, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = line == `[remote "origin"]`
			continue
		}
		if !in {
			continue
		}
		if v, ok := strings.CutPrefix(line, "url"); ok {
			v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "="))
			return WebURL(v)
		}
	}
	return ""
}

// WebURL turns a git remote into an https URL that can be used for
// blob links. Credentials in the URL are dropped. Unknown forms return "".
func WebURL(remote string) string {
	r := strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	switch {
	case strings.HasPrefix(r, "git@"):
		// git@github.com:owner/repo
		host, p, ok := strings.Cut(strings.TrimPrefix(r, "git@"), ":")
		if !ok {
			return ""
		}
		return "https://" + host + "/" + p
	case strings.HasPrefix(r, "ssh://"):
		r = strings.TrimPrefix(r, "ssh://")
		if i := strings.Index(r, "@"); i >= 0 {
			r = r[i+1:]
		}
		host, p, _ := strings.Cut(r, "/")
		if i := strings.Index(host, ":"); i >= 0 {
			host = host[:i]
		}
		return "https://" + host + "/" + p
	case strings.HasPrefix(r, "https://"), strings.HasPrefix(r, "http://"):
		scheme, rest, _ := strings.Cut(r, "://")
		if i := strings.Index(rest, "@"); i >= 0 && i < strings.Index(rest+"/", "/") {
			rest = rest[i+1:]
		}
		return scheme + "://" + rest
	}
	return ""
}

func sortStrings(s []string) { sort.Strings(s) }

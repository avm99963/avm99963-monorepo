package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type compiledPattern struct {
	segments    []string
	hasWildcard bool
	rule        Rule
}

type pathMatch struct {
	rule        Rule
	matchedPath string
	subpath     string
	captures    []string
}

type packageMetadata struct {
	ImportPrefix string
	VCS          string
	RepoURL      string
	HasGoSource  bool
	HomeURL      string
	DirTemplate  string
	FileTemplate string
	RedirectURL  string
}

var pageTemplate = template.Must(template.New("vanity").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="go-import" content="{{.ImportPrefix}} {{.VCS}} {{.RepoURL}}">
{{- if .HasGoSource}}
<meta name="go-source" content="{{.ImportPrefix}} {{.HomeURL}} {{.DirTemplate}} {{.FileTemplate}}">
{{- end}}
</head>
<body>
<a href="{{.RedirectURL}}">{{.ImportPrefix}}</a>
</body>
</html>
`))

// Handler serves Go vanity import metadata and browser redirects.
type Handler struct {
	host             string
	patterns         []compiledPattern
	reservedPrefixes map[string]struct{}
}

// NewHandler compiles routing patterns from cfg and returns a Handler.
func NewHandler(cfg *Config) (*Handler, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config must not be nil")
	}

	patterns, literalPatterns := compilePatterns(cfg.Rules)
	reservedPrefixes := computeReservedPrefixes(patterns, literalPatterns)

	return &Handler{
		host:             cfg.Host,
		patterns:         patterns,
		reservedPrefixes: reservedPrefixes,
	}, nil
}

func compilePatterns(rules []Rule) ([]compiledPattern, map[string]struct{}) {
	literalPatterns := make(map[string]struct{})
	var patterns []compiledPattern

	for _, rule := range rules {
		for _, raw := range rule.Patterns {
			segs := strings.Split(raw, "/")
			hasWildcard := slices.Contains(segs, "*")
			if !hasWildcard {
				literalPatterns[raw] = struct{}{}
			}
			patterns = append(patterns, compiledPattern{
				segments:    segs,
				hasWildcard: hasWildcard,
				rule:        rule,
			})
		}
	}

	return patterns, literalPatterns
}

// computeReservedPrefixes reserves literal prefixes of multi-segment patterns
// (e.g. "forks" from "forks/*") so requesting "/forks" returns 404 instead of
// matching a fallback "*" rule, unless "forks" is explicitly configured.
func computeReservedPrefixes(patterns []compiledPattern, literalPatterns map[string]struct{}) map[string]struct{} {
	reserved := make(map[string]struct{})
	for _, p := range patterns {
		if len(p.segments) < 2 {
			continue
		}
		for k := 1; k < len(p.segments); k++ {
			if p.segments[k-1] == "*" {
				break
			}
			prefix := strings.Join(p.segments[:k], "/")
			if _, ok := literalPatterns[prefix]; !ok {
				reserved[prefix] = struct{}{}
			}
		}
	}
	return reserved
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !isReadOnlyMethod(r.Method) {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if r.URL.Path == "/.well-known/healthz" {
		serveHealthz(w, r)
		return
	}

	if isIgnoredPath(r.URL.Path) {
		http.NotFound(w, r)
		return
	}

	h.servePackage(w, r)
}

func isReadOnlyMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func isIgnoredPath(path string) bool {
	switch path {
	case "/", "/favicon.ico", "/robots.txt":
		return true
	default:
		return false
	}
}

func serveHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte("ok\n"))
	}
}

func (h *Handler) servePackage(w http.ResponseWriter, r *http.Request) {
	match, ok := h.matchPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	host := h.resolveHost(r)
	if host == "" {
		http.Error(w, "missing host", http.StatusBadRequest)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=300")

	pkg := buildPackageMetadata(host, match)

	if r.URL.Query().Get("go-get") != "1" {
		http.Redirect(w, r, pkg.RedirectURL, http.StatusFound)
		return
	}

	writeGoGetPage(w, r, pkg)
}

func writeGoGetPage(w http.ResponseWriter, r *http.Request, pkg packageMetadata) {
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, pkg); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = buf.WriteTo(w)
	}
}

func (h *Handler) resolveHost(r *http.Request) string {
	if h.host != "" {
		return h.host
	}
	return r.Host
}

func (h *Handler) matchPath(rawPath string) (pathMatch, bool) {
	segments, ok := parseRequestSegments(rawPath)
	if !ok {
		return pathMatch{}, false
	}
	return h.matchSegments(segments)
}

func (h *Handler) matchSegments(segments []string) (pathMatch, bool) {
	for _, p := range h.patterns {
		captures, ok := matchPattern(p.segments, segments)
		if !ok {
			continue
		}

		matchedLen := len(p.segments)
		matchedPath := strings.Join(segments[:matchedLen], "/")
		if p.hasWildcard {
			if _, reserved := h.reservedPrefixes[matchedPath]; reserved {
				continue
			}
		}

		return pathMatch{
			rule:        p.rule,
			matchedPath: matchedPath,
			subpath:     strings.Join(segments[matchedLen:], "/"),
			captures:    captures,
		}, true
	}

	return pathMatch{}, false
}

func matchPattern(pattern, segments []string) ([]string, bool) {
	if len(segments) < len(pattern) {
		return nil, false
	}

	var captures []string
	for i, patSeg := range pattern {
		if patSeg == "*" {
			captures = append(captures, segments[i])
		} else if patSeg != segments[i] {
			return nil, false
		}
	}
	return captures, true
}

func buildPackageMetadata(host string, m pathMatch) packageMetadata {
	replacer := newPlaceholderReplacer(m.matchedPath, m.captures)
	repoURL := replacer.Replace(m.rule.Repo)
	homeURL := repoURL
	if m.rule.Home != "" {
		homeURL = replacer.Replace(m.rule.Home)
	}
	dirTmpl := replacer.Replace(m.rule.Dir)
	fileTmpl := replacer.Replace(m.rule.File)

	return packageMetadata{
		ImportPrefix: host + "/" + m.matchedPath,
		VCS:          m.rule.VCS,
		RepoURL:      repoURL,
		HasGoSource:  m.rule.Home != "" && m.rule.Dir != "" && m.rule.File != "",
		HomeURL:      homeURL,
		DirTemplate:  dirTmpl,
		FileTemplate: fileTmpl,
		RedirectURL:  resolveRedirectURL(homeURL, dirTmpl, m.subpath),
	}
}

func resolveRedirectURL(homeURL, dirTmpl, subpath string) string {
	if subpath == "" || dirTmpl == "" {
		return homeURL
	}
	return strings.NewReplacer(
		"{/dir}", "/"+subpath,
		"{dir}", subpath,
	).Replace(dirTmpl)
}

func newPlaceholderReplacer(matchedPath string, captures []string) *strings.Replacer {
	oldnewPairs := make([]string, 0, 2*(1+len(captures)))
	oldnewPairs = append(oldnewPairs, "{path}", matchedPath)
	for i, c := range captures {
		oldnewPairs = append(oldnewPairs, "{"+strconv.Itoa(i+1)+"}", c)
	}
	return strings.NewReplacer(oldnewPairs...)
}

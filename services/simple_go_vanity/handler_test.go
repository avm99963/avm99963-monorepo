package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const gomodulesConfigJSON = `{
	"host": "gomodules.avm99963.com",
	"rules": [
		{
			"patterns": [
				"forks/*",
				"gitwatcher",
				"google-groups-takeout",
				"hgu-sipsettings-reverter",
				"hichip2mqtt",
				"twpt-server",
				"vulnzybot",
				"webext",
				"zenithplanner"
			],
			"repo": "https://gerrit.avm99963.com/gomodules/{path}",
			"home": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}",
			"dir": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}",
			"file": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}/{file}#{line}"
		},
		{
			"patterns": ["*"],
			"repo": "https://gerrit.avm99963.com/{path}",
			"home": "https://gerrit.avm99963.com/plugins/gitiles/{path}",
			"dir": "https://gerrit.avm99963.com/plugins/gitiles/{path}/+/HEAD{/dir}",
			"file": "https://gerrit.avm99963.com/plugins/gitiles/{path}/+/HEAD{/dir}/{file}#{line}"
		}
	]
}`

func newTestHandler(t *testing.T, rawJSON string) http.Handler {
	t.Helper()
	cfg, err := ParseConfig(strings.NewReader(rawJSON))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	h, err := NewHandler(cfg)
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	return h
}

func TestGomodulesGoGet(t *testing.T) {
	h := newTestHandler(t, gomodulesConfigJSON)

	tests := []struct {
		name         string
		target       string
		wantGoImport string
		wantGoSource string
	}{
		{
			name:         "legacy repo root",
			target:       "/twpt-server?go-get=1",
			wantGoImport: `gomodules.avm99963.com/twpt-server git https://gerrit.avm99963.com/gomodules/twpt-server`,
			wantGoSource: `gomodules.avm99963.com/twpt-server https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server/+/HEAD{/dir}/{file}#{line}`,
		},
		{
			name:         "legacy repo subpackage",
			target:       "/twpt-server/pkg/foo?go-get=1",
			wantGoImport: `gomodules.avm99963.com/twpt-server git https://gerrit.avm99963.com/gomodules/twpt-server`,
			wantGoSource: `gomodules.avm99963.com/twpt-server https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server/+/HEAD{/dir}/{file}#{line}`,
		},
		{
			name:         "forks wildcard repo",
			target:       "/forks/parsemail?go-get=1",
			wantGoImport: `gomodules.avm99963.com/forks/parsemail git https://gerrit.avm99963.com/gomodules/forks/parsemail`,
			wantGoSource: `gomodules.avm99963.com/forks/parsemail https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail/+/HEAD{/dir}/{file}#{line}`,
		},
		{
			name:         "forks wildcard subpackage",
			target:       "/forks/parsemail/sub/pkg?go-get=1",
			wantGoImport: `gomodules.avm99963.com/forks/parsemail git https://gerrit.avm99963.com/gomodules/forks/parsemail`,
			wantGoSource: `gomodules.avm99963.com/forks/parsemail https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/parsemail/+/HEAD{/dir}/{file}#{line}`,
		},
		{
			name:         "root fallback new repo",
			target:       "/newpkg?go-get=1",
			wantGoImport: `gomodules.avm99963.com/newpkg git https://gerrit.avm99963.com/newpkg`,
			wantGoSource: `gomodules.avm99963.com/newpkg https://gerrit.avm99963.com/plugins/gitiles/newpkg https://gerrit.avm99963.com/plugins/gitiles/newpkg/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/newpkg/+/HEAD{/dir}/{file}#{line}`,
		},
		{
			name:         "root fallback new repo subpackage",
			target:       "/newpkg/internal/a?go-get=1",
			wantGoImport: `gomodules.avm99963.com/newpkg git https://gerrit.avm99963.com/newpkg`,
			wantGoSource: `gomodules.avm99963.com/newpkg https://gerrit.avm99963.com/plugins/gitiles/newpkg https://gerrit.avm99963.com/plugins/gitiles/newpkg/+/HEAD{/dir} https://gerrit.avm99963.com/plugins/gitiles/newpkg/+/HEAD{/dir}/{file}#{line}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Fatalf("Content-Type = %q, want text/html", ct)
			}
			if nosniff := rec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
				t.Fatalf("X-Content-Type-Options = %q, want nosniff", nosniff)
			}

			// This test is not perfect because we're not escaping the wantGoImport
			// and wantGoSource URLs like the HTML template would, but for our test
			// cases it should work since there's no escaping to be done.
			body := html.UnescapeString(rec.Body.String())
			wantImportTag := `<meta name="go-import" content="` + tc.wantGoImport + `">`
			if !strings.Contains(body, wantImportTag) {
				t.Errorf("body missing %s\ngot:\n%s", wantImportTag, rec.Body.String())
			}
			wantSourceTag := `<meta name="go-source" content="` + tc.wantGoSource + `">`
			if !strings.Contains(body, wantSourceTag) {
				t.Errorf("body missing %s\ngot:\n%s", wantSourceTag, rec.Body.String())
			}
		})
	}
}

func TestGomodulesBrowserRedirects(t *testing.T) {
	h := newTestHandler(t, gomodulesConfigJSON)

	tests := []struct {
		name         string
		target       string
		wantLocation string
	}{
		{
			name:         "legacy repo root",
			target:       "/twpt-server",
			wantLocation: "https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server",
		},
		{
			name:         "legacy repo subpackage",
			target:       "/twpt-server/pkg/foo",
			wantLocation: "https://gerrit.avm99963.com/plugins/gitiles/gomodules/twpt-server/+/HEAD/pkg/foo",
		},
		{
			name:         "new fork subpackage",
			target:       "/forks/newfork/pkg",
			wantLocation: "https://gerrit.avm99963.com/plugins/gitiles/gomodules/forks/newfork/+/HEAD/pkg",
		},
		{
			name:         "root fallback subpackage",
			target:       "/newpkg/internal/a",
			wantLocation: "https://gerrit.avm99963.com/plugins/gitiles/newpkg/+/HEAD/internal/a",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusFound {
				t.Fatalf("status = %d, want 302", rec.Code)
			}
			if loc := rec.Header().Get("Location"); loc != tc.wantLocation {
				t.Fatalf("Location = %q, want %q", loc, tc.wantLocation)
			}
		})
	}
}

func TestPrefixProtectionAndEdgeCases(t *testing.T) {
	h := newTestHandler(t, gomodulesConfigJSON)

	notFoundPaths := []string{
		"/",
		"/favicon.ico",
		"/robots.txt",
		"/forks",
		"/forks/",
		"/forks?go-get=1",
		"//twpt-server",
		"/../etc/passwd",
		"/twpt-server/..",
		"/twpt-server/.",
		"/foo%20bar",
	}

	for _, p := range notFoundPaths {
		t.Run("404_"+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s status = %d, want 404", p, rec.Code)
			}
		})
	}

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/twpt-server", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
		if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Fatalf("Allow = %q, want GET, HEAD", allow)
		}
	})

	t.Run("HEAD go-get=1", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, "/twpt-server?go-get=1", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("expected empty body for HEAD, got %d bytes", rec.Body.Len())
		}
	})

	t.Run("HEAD browser redirect", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, "/twpt-server", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc == "" {
			t.Fatal("expected Location header on HEAD redirect")
		}
	})

	t.Run("healthz", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/.well-known/healthz", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.String() != "ok\n" {
			t.Fatalf("body = %q, want ok\\n", rec.Body.String())
		}
	})
}

func TestGenericConfigFeatures(t *testing.T) {
	raw := `{
		"rules": [
			{
				"patterns": ["forks/special"],
				"repo": "https://codeberg.org/me/special-fork"
			},
			{
				"patterns": ["tools/*"],
				"repo": "https://github.com/myorg/{1}",
				"home": "https://github.com/myorg/{1}",
				"dir": "https://github.com/myorg/{1}/tree/main{/dir}",
				"file": "https://github.com/myorg/{1}/blob/main{/dir}/{file}#L{line}"
			},
			{
				"patterns": ["dirplace/*"],
				"repo": "https://example.com/{1}",
				"home": "https://example.com/{1}",
				"dir": "https://example.com/{1}/tree/{dir}",
				"file": "https://example.com/{1}/blob/{dir}/{file}#{line}"
			}
		]
	}`

	h := newTestHandler(t, raw)

	t.Run("minimal rule omits go-source and uses request Host", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://go.example.org/forks/special/sub?go-get=1", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `content="go.example.org/forks/special git https://codeberg.org/me/special-fork"`) {
			t.Errorf("unexpected go-import tag in:\n%s", body)
		}
		if strings.Contains(body, `name="go-source"`) {
			t.Errorf("expected no go-source tag when home/dir/file omitted, got:\n%s", body)
		}
	})

	t.Run("minimal rule browser redirect falls back to repo", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://go.example.org/forks/special/sub", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://codeberg.org/me/special-fork" {
			t.Fatalf("Location = %q, want https://codeberg.org/me/special-fork", loc)
		}
	})

	t.Run("capture placeholder {1}", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://go.example.org/tools/cli?go-get=1", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `content="go.example.org/tools/cli git https://github.com/myorg/cli"`) {
			t.Errorf("unexpected go-import tag in:\n%s", body)
		}
	})

	t.Run("{dir} placeholder redirect", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://go.example.org/dirplace/app/cmd/server", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://example.com/app/tree/cmd/server" {
			t.Fatalf("Location = %q, want https://example.com/app/tree/cmd/server", loc)
		}
	})

	t.Run("unmatched path returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://go.example.org/other/pkg?go-get=1", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})
}

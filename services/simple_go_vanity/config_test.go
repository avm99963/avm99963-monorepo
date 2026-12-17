package main

import (
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"
)

func TestLoadConfigFromJSON(t *testing.T) {
	raw := `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`

	called := false
	openFile := func(string) (io.ReadCloser, error) {
		called = true
		return nil, fs.ErrNotExist
	}

	cfg, err := loadConfig("", raw, openFile)
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if called {
		t.Fatal("openFile was called when loading from CONFIG_JSON")
	}
	if len(cfg.Rules) != 1 {
		t.Fatalf("len(Rules) = %d, want 1", len(cfg.Rules))
	}
}

func TestLoadConfigFromPath(t *testing.T) {
	const wantPath = "/etc/vanity/config.json"
	raw := `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`

	var gotPath string
	openFile := func(name string) (io.ReadCloser, error) {
		gotPath = name
		return io.NopCloser(strings.NewReader(raw)), nil
	}

	cfg, err := loadConfig(wantPath, "", openFile)
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if gotPath != wantPath {
		t.Fatalf("opened path = %q, want %q", gotPath, wantPath)
	}
	if len(cfg.Rules) != 1 {
		t.Fatalf("len(Rules) = %d, want 1", len(cfg.Rules))
	}
}

func TestLoadConfigSourceErrors(t *testing.T) {
	tests := []struct {
		name       string
		configPath string
		configJSON string
		openErr    error
	}{
		{
			name: "neither set",
		},
		{
			name:       "both set",
			configPath: "/etc/vanity/config.json",
			configJSON: `{"rules":[]}`,
		},
		{
			name:       "file open error",
			configPath: "/etc/vanity/missing.json",
			openErr:    fs.ErrNotExist,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			openFile := func(string) (io.ReadCloser, error) {
				return nil, tc.openErr
			}
			if _, err := loadConfig(tc.configPath, tc.configJSON, openFile); err == nil {
				t.Fatal("loadConfig() expected error, got nil")
			}
		})
	}
}

func TestParseConfigPopulatesFields(t *testing.T) {
	raw := `{
		"host": "gomodules.avm99963.com",
		"rules": [
			{
				"patterns": ["forks/*", "twpt-server"],
				"vcs": "git",
				"repo": "https://gerrit.avm99963.com/gomodules/{path}",
				"home": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}",
				"dir": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}",
				"file": "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}/{file}#{line}"
			}
		]
	}`

	cfg, err := ParseConfig(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}

	want := &Config{
		Host: "gomodules.avm99963.com",
		Rules: []Rule{
			{
				Patterns: []string{"forks/*", "twpt-server"},
				VCS:      "git",
				Repo:     "https://gerrit.avm99963.com/gomodules/{path}",
				Home:     "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}",
				Dir:      "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}",
				File:     "https://gerrit.avm99963.com/plugins/gitiles/gomodules/{path}/+/HEAD{/dir}/{file}#{line}",
			},
		},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("ParseConfig() = %+v, want %+v", cfg, want)
	}
}

func TestParseConfigDefaultsVCSToGit(t *testing.T) {
	raw := `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`

	cfg, err := ParseConfig(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	if cfg.Rules[0].VCS != "git" {
		t.Fatalf("VCS = %q, want git", cfg.Rules[0].VCS)
	}
}

func TestParseConfigPreservesCustomVCS(t *testing.T) {
	raw := `{"rules": [{"patterns": ["*"], "vcs": "hg", "repo": "https://example.com/{path}"}]}`

	cfg, err := ParseConfig(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	if cfg.Rules[0].VCS != "hg" {
		t.Fatalf("VCS = %q, want hg", cfg.Rules[0].VCS)
	}
}

func TestParseConfigAllowsEmptyHost(t *testing.T) {
	raw := `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`

	cfg, err := ParseConfig(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	if cfg.Host != "" {
		t.Fatalf("Host = %q, want empty", cfg.Host)
	}
}

func TestParseConfigTrimsHostWhitespace(t *testing.T) {
	raw := `{"host": "  go.example.com  ", "rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`

	cfg, err := ParseConfig(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	if cfg.Host != "go.example.com" {
		t.Fatalf("Host = %q, want go.example.com", cfg.Host)
	}
}

func TestParseConfigValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{
			name: "unknown field",
			json: `{"extra": true, "rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "trailing data",
			json: `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]} {}`,
		},
		{
			name: "invalid host with scheme",
			json: `{"host": "https://example.com", "rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "invalid host with path",
			json: `{"host": "example.com/sub", "rules": [{"patterns": ["*"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "empty rules",
			json: `{"rules": []}`,
		},
		{
			name: "empty patterns",
			json: `{"rules": [{"patterns": [], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "empty pattern string",
			json: `{"rules": [{"patterns": [""], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "leading slash in pattern",
			json: `{"rules": [{"patterns": ["/foo"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "trailing slash in pattern",
			json: `{"rules": [{"patterns": ["foo/"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "double slash in pattern",
			json: `{"rules": [{"patterns": ["foo//bar"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "dotdot segment in pattern",
			json: `{"rules": [{"patterns": ["foo/../bar"], "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "missing repo",
			json: `{"rules": [{"patterns": ["*"]}]}`,
		},
		{
			name: "whitespace in vcs",
			json: `{"rules": [{"patterns": ["*"], "vcs": "git svn", "repo": "https://example.com/{path}"}]}`,
		},
		{
			name: "whitespace in repo URL",
			json: `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path} extra"}]}`,
		},
		{
			name: "invalid repo URL",
			json: `{"rules": [{"patterns": ["*"], "repo": "not-a-url"}]}`,
		},
		{
			name: "zero capture index",
			json: `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{0}"}]}`,
		},
		{
			name: "out of range capture index across patterns",
			json: `{"rules": [{"patterns": ["*/*", "*"], "repo": "https://example.com/{2}"}]}`,
		},
		{
			name: "invalid home URL",
			json: `{"rules": [{"patterns": ["*"], "repo": "https://example.com/{path}", "home": "/relative"}]}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseConfig(strings.NewReader(tc.json)); err == nil {
				t.Fatalf("ParseConfig() expected error for %s, got nil", tc.name)
			}
		})
	}
}

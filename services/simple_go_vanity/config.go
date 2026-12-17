package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Config defines the vanity host and ordered rewrite rules.
type Config struct {
	Host  string `json:"host"`
	Rules []Rule `json:"rules"`
}

// Rule maps matching import path patterns to VCS and source URLs.
type Rule struct {
	Patterns []string `json:"patterns"`
	VCS      string   `json:"vcs"`
	Repo     string   `json:"repo"`
	Home     string   `json:"home"`
	Dir      string   `json:"dir"`
	File     string   `json:"file"`
}

var placeholderRegexp = regexp.MustCompile(`\{([0-9]+)\}`)

// LoadConfig loads configuration from either a file path or an inline JSON string.
func LoadConfig(configPath, configJSON string) (*Config, error) {
	return loadConfig(configPath, configJSON, func(name string) (io.ReadCloser, error) {
		return os.Open(name)
	})
}

func loadConfig(configPath, configJSON string, openFile func(string) (io.ReadCloser, error)) (*Config, error) {
	hasPath := strings.TrimSpace(configPath) != ""
	hasJSON := strings.TrimSpace(configJSON) != ""

	if hasPath && hasJSON {
		return nil, errors.New("only one of CONFIG_PATH or CONFIG_JSON may be set")
	}
	if !hasPath && !hasJSON {
		return nil, errors.New("one of CONFIG_PATH or CONFIG_JSON must be set")
	}

	if !hasPath {
		return ParseConfig(strings.NewReader(configJSON))
	} else {
		f, err := openFile(configPath)
		if err != nil {
			return nil, fmt.Errorf("opening config file: %w", err)
		}
		defer f.Close()
		return ParseConfig(f)
	}
}

// ParseConfig decodes and validates JSON configuration from r.
func ParseConfig(r io.Reader) (*Config, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decoding config JSON: %w", err)
	}

	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("unexpected trailing data after JSON config")
	}

	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func validateConfig(cfg *Config) error {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host != "" {
		if strings.Contains(cfg.Host, "://") || strings.Contains(cfg.Host, "/") || containsWhitespace(cfg.Host) {
			return fmt.Errorf("invalid host %q: must be a bare host[:port] without scheme, path, or whitespace", cfg.Host)
		}
	}

	if len(cfg.Rules) == 0 {
		return errors.New("config must define at least one rule")
	}

	for i := range cfg.Rules {
		if err := validateRule(i, &cfg.Rules[i]); err != nil {
			return err
		}
	}
	return nil
}

func validateRule(idx int, r *Rule) error {
	if len(r.Patterns) == 0 {
		return fmt.Errorf("rule %d: patterns must not be empty", idx)
	}

	minWildcards := -1
	for _, p := range r.Patterns {
		wildcards, err := validatePattern(p)
		if err != nil {
			return fmt.Errorf("rule %d: %w", idx, err)
		}
		if minWildcards == -1 || wildcards < minWildcards {
			minWildcards = wildcards
		}
	}

	if r.VCS == "" {
		r.VCS = "git"
	} else if containsWhitespace(r.VCS) {
		return fmt.Errorf("rule %d: vcs %q must not contain whitespace", idx, r.VCS)
	}

	if r.Repo == "" {
		return fmt.Errorf("rule %d: repo is required", idx)
	}

	urlFields := []struct {
		name string
		val  string
	}{
		{"repo", r.Repo},
		{"home", r.Home},
		{"dir", r.Dir},
		{"file", r.File},
	}

	for _, f := range urlFields {
		if f.val == "" {
			continue
		}
		if err := validateURLTemplate(f.name, f.val, minWildcards); err != nil {
			return fmt.Errorf("rule %d: %w", idx, err)
		}
	}

	return nil
}

func validatePattern(p string) (int, error) {
	if p == "" {
		return 0, errors.New("pattern must not be empty")
	}
	if strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return 0, fmt.Errorf("pattern %q must not start or end with '/'", p)
	}
	if strings.Contains(p, "//") {
		return 0, fmt.Errorf("pattern %q must not contain '//'", p)
	}

	segments := strings.Split(p, "/")
	wildcards := 0
	for _, seg := range segments {
		if seg == "*" {
			wildcards++
			continue
		}
		if !isValidPathSegment(seg) {
			return 0, fmt.Errorf("pattern %q has invalid segment %q", p, seg)
		}
	}
	return wildcards, nil
}

func validateURLTemplate(field, tmpl string, minWildcards int) error {
	if containsWhitespace(tmpl) {
		return fmt.Errorf("%s template %q must not contain whitespace", field, tmpl)
	}

	for _, match := range placeholderRegexp.FindAllStringSubmatch(tmpl, -1) {
		n, err := strconv.Atoi(match[1])
		if err != nil || n < 1 || n > minWildcards {
			return fmt.Errorf("%s template %q references invalid capture %s (available captures: %d)", field, tmpl, match[0], minWildcards)
		}
	}

	sanitized := placeholderRegexp.ReplaceAllString(tmpl, "x")
	sanitized = strings.NewReplacer(
		"{path}", "x",
		"{/dir}", "/x",
		"{dir}", "x",
		"{file}", "x",
		"{line}", "1",
	).Replace(sanitized)

	u, err := url.Parse(sanitized)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%s template %q must be a valid URL with scheme and host", field, tmpl)
	}
	return nil
}

func containsWhitespace(s string) bool {
	return strings.IndexFunc(s, unicode.IsSpace) >= 0
}

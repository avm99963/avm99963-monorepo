package main

import (
	"regexp"
	"strings"
)

var segmentRegexp = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)

func parseRequestSegments(rawPath string) ([]string, bool) {
	if strings.Contains(rawPath, "//") {
		return nil, false
	}

	trimmed := strings.TrimPrefix(rawPath, "/")
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" {
		return nil, false
	}

	segments := strings.Split(trimmed, "/")
	for _, seg := range segments {
		if !isValidPathSegment(seg) {
			return nil, false
		}
	}
	return segments, true
}

func isValidPathSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return false
	}
	return segmentRegexp.MatchString(seg)
}

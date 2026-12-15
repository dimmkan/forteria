package namespaces

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxDepth = 20
	MaxPath  = 255
)

var pathPattern = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)

func ValidPath(value string, namespace bool) bool {
	minimum := 1
	if namespace {
		minimum = 2
	}
	length := utf8.RuneCountInString(value)
	if length < minimum || length > MaxPath || !pathPattern.MatchString(value) {
		return false
	}
	if strings.HasSuffix(value, ".") || strings.HasSuffix(value, "-") {
		return false
	}
	lower := strings.ToLower(value)
	return !strings.HasSuffix(lower, ".git") && !strings.HasSuffix(lower, ".atom")
}

func ValidVisibility(value string) bool {
	return value == "private" || value == "internal" || value == "public"
}

func VisibilityLevel(value string) int {
	switch value {
	case "public":
		return 0
	case "internal":
		return 10
	case "private":
		return 20
	default:
		return -1
	}
}

func VisibilityAllowed(child, parent string) bool {
	return ValidVisibility(child) && VisibilityLevel(child) >= VisibilityLevel(parent)
}

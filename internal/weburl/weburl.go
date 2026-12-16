package weburl

import (
	"fmt"
	"net/url"
	"strings"
)

func Normalize(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL must be an absolute HTTP(S) URL with a hostname")
	}
	if parsed.User != nil {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL must not contain userinfo")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL must not contain query or fragment")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL path-based deployment is not supported")
	}
	parsed.Path = ""
	parsed.RawPath = ""
	return parsed.String(), nil
}

type Builder struct {
	base string
}

func NewBuilder(base string) Builder {
	return Builder{base: base}
}

func (b Builder) Project(fullPath string, clone bool) string {
	suffix := ""
	if clone {
		suffix = ".git"
	}
	return b.base + "/" + escapePath(fullPath) + suffix
}

func escapePath(value string) string {
	parts := strings.Split(value, "/")
	for index := range parts {
		parts[index] = url.PathEscape(parts[index])
	}
	return strings.Join(parts, "/")
}

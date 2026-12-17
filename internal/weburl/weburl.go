package weburl

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

var errInvalidExternalURLPort = errors.New("FORTERIA_EXTERNAL_URL: invalid external URL port")

func Normalize(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		if strings.Contains(err.Error(), "invalid port") || strings.Contains(err.Error(), "invalid control character") {
			return "", errInvalidExternalURLPort
		}
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL must be an absolute HTTP(S) URL with a hostname")
	}
	if parsed.Opaque != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", fmt.Errorf("FORTERIA_EXTERNAL_URL must be an absolute HTTP(S) URL with a hostname")
	}
	if err := validateAuthority(parsed); err != nil {
		return "", err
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

func validateAuthority(parsed *url.URL) error {
	if strings.HasSuffix(parsed.Host, ":") {
		return errInvalidExternalURLPort
	}
	port := parsed.Port()
	if port != "" {
		if _, _, err := net.SplitHostPort(parsed.Host); err != nil {
			return errInvalidExternalURLPort
		}
		for _, digit := range port {
			if digit < '0' || digit > '9' {
				return errInvalidExternalURLPort
			}
		}
		value, err := strconv.ParseUint(port, 10, 16)
		if err != nil || value == 0 {
			return errInvalidExternalURLPort
		}
	} else if strings.Contains(parsed.Host, ":") && !strings.HasPrefix(parsed.Host, "[") {
		return errInvalidExternalURLPort
	}
	if strings.HasPrefix(parsed.Host, "[") {
		address, err := netip.ParseAddr(parsed.Hostname())
		if err != nil || !address.Is6() {
			return fmt.Errorf("FORTERIA_EXTERNAL_URL must be an absolute HTTP(S) URL with a hostname")
		}
	}
	return nil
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

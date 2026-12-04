// Package redact removes network identifiers from reports before they are
// shared in issues, chats, or monitoring systems.
package redact

import (
	"net"
	"os"
	"regexp"
	"strings"
)

var (
	ipv4Candidate = regexp.MustCompile(`(?i)(^|[^0-9.])((?:[0-9]{1,3}\.){3}[0-9]{1,3}(?:/[0-9]{1,2})?)($|[^0-9.])`)
	ipv6Candidate = regexp.MustCompile(`(?i)(^|[^0-9a-z])([0-9a-f:]*:[0-9a-f:]+(?:/[0-9]{1,3})?)($|[^0-9a-z])`)
)

func validIPOrCIDR(value string) bool {
	if strings.Contains(value, "/") {
		ip, _, err := net.ParseCIDR(value)
		return err == nil && ip != nil
	}
	return net.ParseIP(value) != nil
}

func replaceCandidates(pattern *regexp.Regexp, input, replacement string) string {
	return pattern.ReplaceAllStringFunc(input, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		if len(parts) != 4 || !validIPOrCIDR(parts[2]) {
			return match
		}
		return parts[1] + replacement + parts[3]
	})
}

func Text(input string, showIdentifiers bool) string {
	if showIdentifiers {
		return input
	}
	result := input
	if hostname, err := os.Hostname(); err == nil && len(hostname) > 2 {
		result = strings.ReplaceAll(result, hostname, "<host>")
	}
	// Run twice so adjacent addresses do not hide one another's boundaries.
	for i := 0; i < 2; i++ {
		result = replaceCandidates(ipv4Candidate, result, "<ipv4>")
		result = replaceCandidates(ipv6Candidate, result, "<ipv6>")
	}
	return result
}

func IP(ip net.IP, showIdentifiers bool) string {
	if showIdentifiers {
		return ip.String()
	}
	if ip.To4() != nil {
		return "<ipv4>"
	}
	return "<ipv6>"
}

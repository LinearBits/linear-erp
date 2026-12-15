// Package ipallowlist validates client IPs against tenant CIDR allowlists.
package ipallowlist

import (
	"net"
	"strings"
)

// IsAllowed returns true when allowedCIDRs is empty (no restriction) or clientIP
// falls within at least one valid CIDR. Unparseable client IPs are rejected when
// CIDRs are configured.
func IsAllowed(clientIP string, allowedCIDRs []string) bool {
	if len(allowedCIDRs) == 0 {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, cidr := range allowedCIDRs {
		_, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			continue
		}
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// NormalizeCIDRs trims and drops invalid entries.
func NormalizeCIDRs(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, cidr := range in {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(cidr); err != nil {
			continue
		}
		out = append(out, cidr)
	}
	return out
}

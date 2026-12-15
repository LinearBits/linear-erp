package systemhttp

import (
	"net"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// maxAllowlistEntries bounds one saved allowlist.
const maxAllowlistEntries = 500

// allowlistCIDRs reads the allowlist as the owner typed it. A bare address is
// its one-host range (/32, /128). An entry that is neither is refused, not
// dropped: an empty list restricts nothing, so a list whose only entry was
// dropped would switch the allowlist off while the save reported success.
func allowlistCIDRs(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	var bad []string
	for _, raw := range in {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil && network != nil {
			out = append(out, entry)
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			if ip.To4() != nil {
				out = append(out, ip.String()+"/32")
			} else {
				out = append(out, ip.String()+"/128")
			}
			continue
		}
		bad = append(bad, entry)
	}
	if len(bad) > 0 {
		shown := bad
		if len(shown) > 3 {
			shown = shown[:3]
		}
		return nil, apperr.Validation("not an IP address or CIDR range: " + strings.Join(shown, ", "))
	}
	if len(out) > maxAllowlistEntries {
		return nil, apperr.Validation("an allowlist holds at most 500 entries")
	}
	return out, nil
}

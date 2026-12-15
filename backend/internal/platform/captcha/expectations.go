package captcha

import (
	"net/url"
	"strings"
)

// matches reports whether a solved token fits the expectations. A token
// carrying another action is refused; one carrying none (a widget rendered
// without data-action) is accepted, so a page that has not set the action yet
// cannot lock every user out.
func (t *Turnstile) matches(hostname, action string) bool {
	if got := strings.TrimSpace(action); t.expect.Action != "" && got != "" && got != t.expect.Action {
		return false
	}
	if len(t.expect.Hostnames) == 0 {
		return true
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostname), "."))
	if host == "" {
		return false
	}
	for _, want := range t.expect.Hostnames {
		if want == host {
			return true
		}
		if suffix, ok := strings.CutPrefix(want, "*"); ok && strings.HasPrefix(suffix, ".") && strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// normalizeHostnames reduces hostnames and origins ("https://*.example.com:443")
// to lower-case hostnames; a bare "*" is dropped rather than matching anything.
func normalizeHostnames(in []string) []string {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		h := strings.ToLower(strings.TrimSpace(raw))
		if strings.Contains(h, "://") {
			if u, err := url.Parse(strings.Replace(h, "*.", "wildcard-label.", 1)); err == nil {
				h = strings.Replace(u.Hostname(), "wildcard-label.", "*.", 1)
			} else {
				h = ""
			}
		} else if host, _, found := strings.Cut(h, ":"); found {
			h = host
		}
		h = strings.TrimSuffix(h, ".")
		if h == "" || h == "*" || strings.Contains(h, "/") {
			continue
		}
		out = append(out, h)
	}
	return out
}

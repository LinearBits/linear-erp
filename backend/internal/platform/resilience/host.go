package resilience

import "net/url"

// HostKey returns scheme://host for a URL, or the raw value when it has no host.
func HostKey(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Scheme + "://" + u.Host
}

// Package redact removes credentials from workflow run history (node inputs,
// outputs, items, traces and error messages) before it is persisted.
package redact

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// Placeholder replaces every redacted value.
const Placeholder = "[REDACTED]"

// escapedPlaceholder is the form Placeholder takes where it is written into a
// URL (its userinfo or a query value).
var escapedPlaceholder = url.QueryEscape(Placeholder)

// Masked reports whether text holds a value this package redacted, in either
// form it writes: the placeholder as it is, or percent-encoded inside a URL
// it rewrote. Code that must not mistake a stored, redacted value for the
// real one asks here.
func Masked(text string) bool {
	return strings.Contains(text, Placeholder) || strings.Contains(text, escapedPlaceholder)
}

// secretKeyTokens match a key once it is lower-cased with "-" and "_" removed.
var secretKeyTokens = []string{
	"password", "passwd", "secret", "token", "apikey", "privatekey", "accesskey",
	"authorization", "authheader", "credential", "cookie", "signature",
	"passphrase", "cvv",
}

// secretKeyNames are credentials only as the whole key: as a token "pin" would
// also match "shipping", "otp" would match "hotpink" and "pass" "passenger".
// ("auth" and "session" often hold an object of settings, not a credential.)
var secretKeyNames = map[string]bool{
	"pin": true, "otp": true, "pass": true, "pwd": true,
	"sid": true, "jwt": true, "sessionid": true, "sessiontoken": true,
}

// notSecretKeys are counters and settings that contain a secret-looking token.
var notSecretKeys = map[string]bool{
	"maxtokens": true, "maxcompletiontokens": true, "maxoutputtokens": true,
	"tokencount": true, "tokens": true, "totaltokens": true, "prompttokens": true,
	"completiontokens": true, "inputtokens": true, "outputtokens": true, "usedtokens": true,
	"tokenlimit": true, "tokenusage": true,
}

// IsSecretKey reports whether a map key names a credential.
func IsSecretKey(key string) bool {
	k := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(key)))
	if k == "" || notSecretKeys[k] {
		return false
	}
	if secretKeyNames[k] {
		return true
	}
	for _, tok := range secretKeyTokens {
		if strings.Contains(k, tok) {
			return true
		}
	}
	return false
}

// Value returns v with credentials redacted: secret-named map keys, the value
// of {name|key, value} header pairs whose name is secret, JSON objects
// embedded in strings, and secrets inside free text (URL query parameters,
// URL userinfo, bearer/basic credentials, key=value fragments).
func Value(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return Map(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = Value(item)
		}
		return out
	case string:
		return String(t)
	case []map[string]any:
		out := make([]map[string]any, len(t))
		for i, item := range t {
			out[i] = Map(item)
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i, item := range t {
			out[i] = String(item)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(t))
		for k, item := range t {
			if IsSecretKey(k) && item != "" {
				out[k] = Placeholder
				continue
			}
			out[k] = String(item)
		}
		return out
	case map[string][]string:
		// http.Header and url.Values.
		out := make(map[string][]string, len(t))
		for k, items := range t {
			redacted := make([]string, len(items))
			for i, item := range items {
				if IsSecretKey(k) && item != "" {
					redacted[i] = Placeholder
				} else {
					redacted[i] = String(item)
				}
			}
			out[k] = redacted
		}
		return out
	default:
		return v
	}
}

// Map returns a redacted copy of m.
func Map(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	pairName := ""
	for _, nk := range []string{"name", "key", "header"} {
		if s, ok := m[nk].(string); ok {
			pairName = s
			break
		}
	}
	for k, v := range m {
		switch {
		case IsSecretKey(k) && v != nil && v != "":
			out[k] = Placeholder
		case pairName != "" && strings.EqualFold(k, "value") && IsSecretKey(pairName) && v != nil && v != "":
			out[k] = Placeholder
		default:
			out[k] = Value(v)
		}
	}
	return out
}

var (
	// authHeaderRe takes the whole value of an Authorization header, whatever
	// its scheme (Bearer, Basic, Bot, Digest, ...), up to the end of the line
	// or a closing quote.
	authHeaderRe = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization)(["']?\s*[=:]\s*["']?)([^"'\r\n]+)`)
	bearerRe     = regexp.MustCompile(`(?i)\b(bearer|basic|token)\s+[A-Za-z0-9\-._~+/]{8,}=*`)
	keyValueRe   = regexp.MustCompile(`(?i)\b([a-z0-9_\-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization|signature|credential)[a-z0-9_\-]*)(["']?\s*[=:]\s*["']?)([^\s"'&,;}]+)`)
	urlRe        = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.\-]*://[^\s"'<>]+`)
	jwtRe        = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
)

// String redacts credentials inside free text such as node error messages
// ("Get https://api.x.com/v1?api_key=...: dial tcp ..."). A string holding a
// JSON object or array is redacted structurally.
func String(s string) string {
	if s == "" {
		return s
	}
	if trimmed := strings.TrimSpace(s); len(trimmed) > 1 && (trimmed[0] == '{' || trimmed[0] == '[') {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.UseNumber()
		var parsed any
		if dec.Decode(&parsed) == nil && !dec.More() {
			if b, err := json.Marshal(Value(parsed)); err == nil {
				return string(b)
			}
		}
	}
	s = urlRe.ReplaceAllStringFunc(s, redactURL)
	s = jwtRe.ReplaceAllString(s, Placeholder)
	s = authHeaderRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := authHeaderRe.FindStringSubmatch(m)
		if len(sub) != 4 || strings.TrimSpace(sub[3]) == Placeholder {
			return m
		}
		return sub[1] + sub[2] + Placeholder
	})
	s = bearerRe.ReplaceAllString(s, "$1 "+Placeholder)
	s = keyValueRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := keyValueRe.FindStringSubmatch(m)
		if len(sub) != 4 || notSecretKeys[strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(sub[1]))] || sub[3] == Placeholder {
			return m
		}
		return sub[1] + sub[2] + Placeholder
	})
	return s
}

func redactURL(raw string) string {
	trail := ""
	for len(raw) > 0 && strings.ContainsRune(".,;:)]}", rune(raw[len(raw)-1])) {
		trail = raw[len(raw)-1:] + trail
		raw = raw[:len(raw)-1]
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Placeholder + trail
	}
	changed := false
	if u.User != nil {
		u.User = url.User(Placeholder)
		changed = true
	}
	if path, redacted := redactPathSecret(u); redacted {
		u.Path, u.RawPath = path, ""
		changed = true
	}
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			if IsSecretKey(k) || strings.EqualFold(k, "key") || strings.EqualFold(k, "sig") || strings.EqualFold(k, "code") {
				q[k] = []string{Placeholder}
				changed = true
			}
		}
		if changed {
			u.RawQuery = q.Encode()
		}
	}
	if !changed {
		return raw + trail
	}
	return u.String() + trail
}

// Messaging providers put the credential in the URL path: a Telegram bot
// token (/bot<id>:<secret>/), a Slack incoming webhook
// (/services/T…/B…/<secret>) and a Discord webhook or interaction token
// (/webhooks/<id>/<token>). redactPathSecret returns the path with that
// segment replaced.
func redactPathSecret(u *url.URL) (string, bool) {
	host := strings.ToLower(u.Hostname())
	segments := strings.Split(u.Path, "/")
	changed := false
	switch {
	case host == "api.telegram.org" || strings.HasSuffix(host, ".telegram.org"):
		for i, segment := range segments {
			if strings.HasPrefix(segment, "bot") && strings.Contains(segment, ":") {
				segments[i], changed = "bot"+Placeholder, true
			}
		}
	case host == "hooks.slack.com":
		for i, segment := range segments {
			if segment == "services" || segment == "workflows" || segment == "triggers" {
				if last := len(segments) - 1; last > i+1 && segments[last] != "" {
					segments[last], changed = Placeholder, true
				}
				break
			}
		}
	case host == "discord.com" || host == "discordapp.com" || strings.HasSuffix(host, ".discord.com") || strings.HasSuffix(host, ".discordapp.com"):
		for i, segment := range segments {
			if segment == "webhooks" && i+2 < len(segments) && segments[i+2] != "" {
				segments[i+2], changed = Placeholder, true
				break
			}
		}
	}
	if !changed {
		return u.Path, false
	}
	return strings.Join(segments, "/"), true
}

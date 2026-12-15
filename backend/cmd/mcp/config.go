package main

import (
	"net/url"
	"regexp"
)

// keywordPassword is the password of a keyword/value connection string
// ("host=db user=app password=secret"), quoted or bare.
var keywordPassword = regexp.MustCompile(`(?i)(password\s*=\s*)('(?:[^'\\]|\\.)*'|\S+)`)

// sanitizeURL masks the password in a connection string for safe logging,
// in the URL form and in the keyword/value form.
func sanitizeURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "[invalid database url]"
	}
	if parsed.Scheme == "" {
		return keywordPassword.ReplaceAllString(rawURL, "${1}*****")
	}
	if parsed.User != nil {
		parsed.User = url.UserPassword(parsed.User.Username(), "*****")
	}
	return parsed.String()
}

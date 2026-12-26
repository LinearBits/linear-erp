package sms

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Twilio signs its requests with HMAC-SHA1; the choice is theirs.
	"encoding/base64"
	neturl "net/url"
	"sort"
	"strings"
)

// ValidSignature reports whether signature (the X-Twilio-Signature header) is
// Twilio's, made with the account's auth token, for a form posted to url: the
// address exactly as Twilio was given it.
func ValidSignature(authToken, url string, form neturl.Values, signature string) bool {
	given, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil || authToken == "" || len(given) != sha1.Size {
		return false
	}
	return hmac.Equal(given, sign(authToken, url, form))
}

func sign(authToken, url string, form neturl.Values) []byte {
	names := make([]string, 0, len(form))
	for name := range form {
		names = append(names, name)
	}
	sort.Strings(names)
	mac := hmac.New(sha1.New, []byte(authToken))
	mac.Write([]byte(url))
	for _, name := range names {
		values := append([]string(nil), form[name]...)
		sort.Strings(values)
		for _, value := range values {
			mac.Write([]byte(name))
			mac.Write([]byte(value))
		}
	}
	return mac.Sum(nil)
}

// Signature is the header Twilio would send for form posted to url. Tests and
// the settings check use it.
func Signature(authToken, url string, form neturl.Values) string {
	return base64.StdEncoding.EncodeToString(sign(authToken, url, form))
}

// Reply is what an incoming text asks for.
type Reply int

const (
	ReplyOther Reply = iota
	ReplyStop
	ReplyStart
)

var (
	stopWords  = map[string]bool{"STOP": true, "STOPALL": true, "UNSUBSCRIBE": true, "CANCEL": true, "END": true, "QUIT": true, "REVOKE": true, "OPTOUT": true}
	startWords = map[string]bool{"START": true, "UNSTOP": true, "YES": true}
)

// ReadReply reads an incoming text. optOutType is Twilio's own reading of it
// (the OptOutType field), which wins when it is there.
func ReadReply(body, optOutType string) Reply {
	switch strings.ToUpper(strings.TrimSpace(optOutType)) {
	case "STOP":
		return ReplyStop
	case "START":
		return ReplyStart
	case "HELP":
		return ReplyOther
	}
	word := strings.ToUpper(strings.Trim(strings.TrimSpace(body), ".!"))
	switch {
	case stopWords[word]:
		return ReplyStop
	case startWords[word]:
		return ReplyStart
	}
	return ReplyOther
}

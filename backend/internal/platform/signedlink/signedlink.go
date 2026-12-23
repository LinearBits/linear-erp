// Package signedlink signs links that start a download without a session. The
// browser opens such a link itself, so the signature in it is the whole check,
// and it is only good for a short time.
package signedlink

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// Lifetime is how long a download can be started. The page asks for a new link
// on every click, so a link in a browser history opens nothing later.
const Lifetime = 15 * time.Minute

// Signer signs the links of one kind of download.
type Signer struct{ key []byte }

// New returns the signer of purpose. Each purpose has its own key, so a link
// signed for one kind of download never opens another.
func New(cfg config.Config, purpose string) Signer {
	base := strings.TrimSpace(cfg.FilesSigningKey)
	if base == "" {
		base = cfg.JWTSecret
	}
	if base == "" {
		return Signer{}
	}
	mac := hmac.New(sha256.New, []byte(base))
	mac.Write([]byte(purpose))
	return Signer{key: mac.Sum(nil)}
}

// Ready reports whether this server can sign links.
func (s Signer) Ready() bool { return len(s.key) > 0 }

func (s Signer) mac(subject, expires string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(subject + "\n" + expires))
	return hex.EncodeToString(mac.Sum(nil))
}

// Token is a secret for subject that this server always gives the same: 32
// bytes, written for an address. It is for a link in a mail that may be sent
// again and has to read the same then. Only its hash is kept.
func (s Signer) Token(subject string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("token\n" + subject))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Query is the query string that lets path open subject until the given time.
func (s Signer) Query(subject string, until time.Time) string {
	expires := strconv.FormatInt(until.Unix(), 10)
	return url.Values{"expires": {expires}, "sig": {s.mac(subject, expires)}}.Encode()
}

// Valid reports whether sig opens subject at the time now.
func (s Signer) Valid(subject, expires, sig string, now time.Time) bool {
	if !s.Ready() || subject == "" {
		return false
	}
	at, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || now.Unix() > at {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(sig), []byte(s.mac(subject, expires))) == 1
}

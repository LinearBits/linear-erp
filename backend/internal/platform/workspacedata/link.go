package workspacedata

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// PublicExportsPath is where a copy is downloaded, relative to the API origin.
const PublicExportsPath = "/api/v1/public/system/workspace-exports/"

// linkLifetime is how long a download can be started. The page asks for a new
// link on every click, so a link in a browser history opens nothing later.
const linkLifetime = 15 * time.Minute

// linkKey derives the key of the download links, so one signed for an uploaded
// file never opens a copy.
func linkKey(cfg config.Config) []byte {
	base := strings.TrimSpace(cfg.FilesSigningKey)
	if base == "" {
		base = cfg.JWTSecret
	}
	if base == "" {
		return nil
	}
	mac := hmac.New(sha256.New, []byte(base))
	mac.Write([]byte("workspace-exports"))
	return mac.Sum(nil)
}

func (s *Service) linkMAC(exportID, expires string) string {
	mac := hmac.New(sha256.New, s.linkKey)
	mac.Write([]byte(exportID + "\n" + expires))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) link(exportID string, until time.Time) string {
	expires := strconv.FormatInt(until.Unix(), 10)
	return PublicExportsPath + url.PathEscape(exportID) + "?" + url.Values{
		"expires": {expires},
		"sig":     {s.linkMAC(exportID, expires)},
	}.Encode()
}

func (s *Service) linkIsValid(exportID, expires, sig string) bool {
	if len(s.linkKey) == 0 || exportID == "" {
		return false
	}
	at, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || s.now().Unix() > at {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(sig), []byte(s.linkMAC(exportID, expires))) == 1
}

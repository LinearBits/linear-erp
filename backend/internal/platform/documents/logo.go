package documents

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

const (
	publicFilesPath = "/api/v1/public/files/"
	maxLogoBytes    = 5 << 20
)

var logoKey = regexp.MustCompile(`^([A-Za-z0-9_-]{1,64})/[A-Za-z0-9_-]{1,64}/[0-9a-f-]{36}\.(?:png|jpe?g|gif|webp)$`)

// Logos reads the logos companies uploaded.
type Logos struct{ files storage.Storage }

// NewLogos reads from the server's file storage.
func NewLogos(cfg config.Config) *Logos {
	files, err := storage.ForConfig(cfg)
	if err != nil {
		return &Logos{}
	}
	return &Logos{files: files}
}

// Of returns the picture a company's logo_url names when it is an upload of the
// tenant's own. An address elsewhere is never fetched, and a paper without its
// logo is still the paper, so nothing here fails.
func (l *Logos) Of(ctx context.Context, tenantID, logoURL string) []byte {
	if l == nil || l.files == nil || tenantID == "" {
		return nil
	}
	address, err := url.Parse(strings.TrimSpace(logoURL))
	if err != nil {
		return nil
	}
	key, ours := strings.CutPrefix(address.Path, publicFilesPath)
	if match := logoKey.FindStringSubmatch(key); !ours || match == nil || match[1] != tenantID {
		return nil
	}
	body, err := l.files.Download(ctx, key)
	if err != nil {
		if !storage.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "documents.logo_failed", logging.ErrorAttr(err))
		}
		return nil
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxLogoBytes+1))
	if err != nil || len(data) > maxLogoBytes {
		return nil
	}
	return data
}

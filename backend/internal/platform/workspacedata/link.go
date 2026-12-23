package workspacedata

import (
	"net/url"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/signedlink"
)

// PublicExportsPath is where a copy is downloaded, relative to the API origin.
const PublicExportsPath = "/api/v1/public/system/workspace-exports/"

func (s *Service) link(exportID string, until time.Time) string {
	return PublicExportsPath + url.PathEscape(exportID) + "?" + s.links.Query(exportID, until)
}

func (s *Service) linkIsValid(exportID, expires, sig string) bool {
	return s.links.Valid(exportID, expires, sig, s.now())
}

const linkLifetime = signedlink.Lifetime

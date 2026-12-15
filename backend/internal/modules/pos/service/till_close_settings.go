package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// posSettings are the company's till rules from Settings → POS (closing the
// till, opening float, discount caps); see possettings.Settings.
type posSettings = possettings.Settings

var defaultPosSettings = possettings.Defaults

// posSettingsFor reads the company's POS settings (the scope's company when
// companyID is empty). A company that never saved them gets the defaults.
func (s *DefaultService) posSettingsFor(ctx context.Context, companyID string) (posSettings, error) {
	companyID = strings.TrimSpace(companyID)
	scope := tenant.FromContext(ctx)
	if companyID == "" {
		companyID = strings.TrimSpace(scope.CompanyID)
	}
	if s.deps.CRUD == nil {
		return defaultPosSettings, nil
	}
	return possettings.Read(ctx, s.deps.CRUD, scope.TenantID, companyID)
}

// exceedsThreshold reports whether a cash difference is more than a threshold,
// ignoring float noise below a thousandth of a minor unit.
func exceedsThreshold(absDifference, threshold float64) bool {
	return absDifference-threshold > 1e-6
}

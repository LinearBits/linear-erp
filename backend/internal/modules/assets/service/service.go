// Package service holds the assets plugin service layer.
package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service provides assets domain validation, and the acquisition and disposal
// of fixed assets with their journals.
type Service struct {
	deps    pluginkit.ServiceDeps
	crud    plugincaps.CRUDPort
	finance plugincaps.FinancePostPort
	txMgr   db.TxManager
	now     func() time.Time
}

// New constructs the assets service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{
		deps:    deps,
		crud:    deps.CRUD,
		finance: pluginkit.FinancePostFromRegistry(deps.Registry),
		txMgr:   deps.TxMgr,
	}
}

// companyToday is today's date on the company's calendar (as UTC midnight, the
// form a DATE column reads and writes). Postings and "not in the future"
// checks follow the company's day: with the server's UTC day, a company east of
// Greenwich could not dispose of an asset "today" in its first hours of the day.
func (s *Service) companyToday(ctx context.Context, companyID string) time.Time {
	return companyday.Today(ctx, s.crud, companyID, s.clock())
}

// ledgerDecimals are the decimals of the company's base currency. The ledger
// holds whole minor units of it, so every amount an asset journal posts is
// rounded to them (0 for JPY, 3 for KWD).
func (s *Service) ledgerDecimals(ctx context.Context, companyID string) (int, error) {
	return plugincaps.CompanyDecimals(ctx, s.crud, companyID)
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

package sales

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
)

// PackBundleKinds: sales keeps the receipt templates the industry packs add.
func (m *SalesModule) PackBundleKinds() []string {
	return []string{industrypacks.KindReceiptTemplate}
}

// PackBundleApp: a receipt template is sales' own.
func (m *SalesModule) PackBundleApp(industrypacks.Bundle) string { return "" }

// InstallPackBundle adds a pack's receipt template to the caller's company.
func (m *SalesModule) InstallPackBundle(ctx context.Context, b industrypacks.Bundle, _ string) (industrypacks.Outcome, error) {
	return service.InstallPackReceiptTemplate(ctx, m.svc.ReceiptTemplates(), m.deps.CRUD, b)
}

var _ industrypacks.Installer = (*SalesModule)(nil)

package finance

import (
	"github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds finance entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Payment", svc.Payments())
	binder.Register("Invoice", svc.Invoices())
	binder.Register("JournalEntry", svc.Journals())
	binder.Register("Account", svc.Accounts())
	binder.Register("Budget", svc.Budgets())
	binder.Register("Currency", svc.Currencies())
	binder.Register("ExchangeRate", svc.ExchangeRates())
	binder.Register("BankRule", svc.BankRules())
	binder.Register("WithholdingType", svc.WithholdingTypes())
	binder.Register("FiscalPeriod", svc.FiscalPeriods())
}

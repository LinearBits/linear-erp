package pos

import (
	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds POS entity CRUD services onto the composition-root binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	// The entities API reads sessions and registers with blind close applied.
	sessions, registers := service.BlindReadServices(svc)
	binder.Register("POSTerminalConfig", svc.TerminalConfigs())
	binder.Register("CashierSession", sessions)
	binder.Register("Register", registers)
	binder.Register("CashMovement", svc.CashMovements())
	binder.Register("EndOfDaySnapshot", svc.EndOfDaySnapshots())
	binder.Register("CashierLedger", svc.CashierLedgers())
	binder.Register("CashTransactionReason", svc.CashTransactionReasons())
	binder.Register("POSModifierGroup", svc.ModifierGroups())
	binder.Register("POSModifierOption", svc.ModifierOptions())
	binder.Register("POSKitchenTicket", svc.KitchenTickets())
	binder.Register("POSKitchenTicketItem", svc.KitchenTicketItems())
}

package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// CompanyAccessChecker verifies user access to a company.
type CompanyAccessChecker interface {
	CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

// DefaultService is the production implementation of the POS [types.Service].
type DefaultService struct {
	*crud.CompositeService
	sessions               *crud.BaseService[types.CashierSession]
	registers              *crud.BaseService[types.Register]
	terminalConfigs        *crud.BaseService[types.POSTerminalConfig]
	cashMovements          *crud.BaseService[types.CashMovement]
	endOfDaySnapshots      *crud.BaseService[endOfDaySnapshot]
	cashierLedgers         *crud.BaseService[cashierLedger]
	cashTransactionReasons *crud.BaseService[cashReason]
	modifierGroups         *crud.BaseService[posModifierGroup]
	modifierOptions        *crud.BaseService[posModifierOption]
	kitchenTickets         *crud.BaseService[posKitchenTicket]
	kitchenTicketItems     *crud.BaseService[posKitchenTicketItem]
	posRepo                types.POSRepository
	companyAccess          CompanyAccessChecker

	// Capability ports of sibling plugins, each resolved on every call.
	inventory       plugincaps.InventoryPort
	salesPolicy     plugincaps.SalesPolicyPort
	catalogLookup   plugincaps.CatalogLookupPort
	customerLookup  plugincaps.CustomerLookupPort
	hrLookup        plugincaps.HRLookupPort
	financeLookup   plugincaps.FinanceLookupPort
	salesPromotions plugincaps.SalesPromotionsPort
	// financePost journals the drawer's own cash: floats, drops and the
	// counted variance at close.
	financePost plugincaps.FinancePostPort
	authz       plugincaps.AuthorizationPort
	// userRoles resolves an account's role in a company: the till roster's
	// role for staff whose HR record names none.
	userRoles pluginkit.Port[plugincaps.UserLookupPort]
	// inventoryLookup reads the register warehouse's stock for the terminal.
	inventoryLookup plugincaps.InventoryLookupPort

	deps pluginkit.ServiceDeps
}

// NewService constructs a POS [DefaultService] over its repository (the
// Postgres repository in production).
func NewService(deps pluginkit.ServiceDeps, repo types.POSRepository) Service {
	crudPort := deps.CRUD
	systemLookup := pluginkit.SystemLookupFromRegistry(deps.Registry)

	sessionCfg := crud.RevisionedEntityConfigFor("CashierSession", "pos")
	sessionCfg.BeforeCreate = NormalizeCashierSessionCreate
	sessionCfg.BeforeUpdate = crud.UpdateHookFromHook(NormalizeCashierSessionUpdate)
	sessionCfg.BeforeDelete = rejectCashierSessionDelete
	cs := crud.NewCompositeServiceFromDeps(sessionCfg, deps)
	terminalConfigCS := crud.NewCompositeServiceFromDeps(newPOSTerminalConfigEntityConfig(crudPort, systemLookup), deps)

	return &DefaultService{
		CompositeService:       cs,
		sessions:               crud.NewBaseService[types.CashierSession](cs),
		registers:              newRegisterService(deps, cs),
		terminalConfigs:        crud.NewBaseService[types.POSTerminalConfig](terminalConfigCS),
		cashMovements:          newCashMovementService(deps),
		endOfDaySnapshots:      newEndOfDaySnapshotService(deps),
		cashierLedgers:         newCashierLedgerService(deps),
		cashTransactionReasons: newCashTransactionReasonService(deps),
		modifierGroups:         newPosModifierGroupService(deps),
		modifierOptions:        newPosModifierOptionService(deps),
		kitchenTickets:         newPosKitchenTicketService(deps),
		kitchenTicketItems:     newPosKitchenTicketItemService(deps),
		posRepo:                repo,
		companyAccess:          deps.CompanyAccess,
		inventory:              pluginkit.InventoryStockFromRegistry(deps.Registry),
		salesPolicy:            pluginkit.SalesPolicyFromRegistry(deps.Registry),
		catalogLookup:          pluginkit.CatalogLookupFromRegistry(deps.Registry),
		customerLookup:         pluginkit.CustomerLookupFromRegistry(deps.Registry),
		hrLookup:               pluginkit.HRLookupFromRegistry(deps.Registry),
		financeLookup:          pluginkit.FinanceLookupFromRegistry(deps.Registry),
		salesPromotions:        pluginkit.SalesPromotionsFromRegistry(deps.Registry),
		financePost:            journalpost.DeferringPost(deps.Registry, deps.Outbox),
		authz:                  pluginkit.AuthorizationFromRegistry(deps.Registry),
		userRoles:              pluginkit.NewPort(deps.Registry, pluginkit.UserLookupCapability),
		inventoryLookup:        pluginkit.InventoryLookupFromRegistry(deps.Registry),
		deps:                   deps,
	}
}

// SalesPolicy returns the sales policy-evaluation capability.
func (s *DefaultService) SalesPolicy() plugincaps.SalesPolicyPort { return s.salesPolicy }

func (s *DefaultService) isPosAllowed(ctx context.Context) bool {
	return s.authz.CheckPermission(ctx, "pos", plugincaps.ActionView) == nil
}

func (s *DefaultService) Registers() crud.Service {
	return s.registers
}

func (s *DefaultService) CashMovements() crud.Service {
	return s.cashMovements
}

func (s *DefaultService) EndOfDaySnapshots() crud.Service {
	return s.endOfDaySnapshots
}

func (s *DefaultService) CashierLedgers() crud.Service {
	return s.cashierLedgers
}

func (s *DefaultService) CashTransactionReasons() crud.Service {
	return s.cashTransactionReasons
}

func (s *DefaultService) TerminalConfigs() crud.Service {
	return s.terminalConfigs
}

func (s *DefaultService) ModifierGroups() crud.Service {
	return s.modifierGroups
}

func (s *DefaultService) ModifierOptions() crud.Service {
	return s.modifierOptions
}

func (s *DefaultService) KitchenTickets() crud.Service {
	return s.kitchenTickets
}

func (s *DefaultService) KitchenTicketItems() crud.Service {
	return s.kitchenTicketItems
}

// isPosTerminalStaffRole matches employees who should be treated as POS terminal staff via HR.pos_role.
// This is stricter than [isPosAllowed] (e.g. "accountant" may have pos:view in RBAC but is not a register role).
// Kept in sync with auth.pin_badge [posAllowedRoles].
func isPosTerminalStaffRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "platform_admin", "company_admin", "tenant_admin", "admin", "manager", "supervisor",
		"cashier", "sales_rep", "inventory_staff", "inventory_clerk", "inventory_manager":
		return true
	default:
		return false
	}
}

// employeeActiveForPOSLogin reports whether the person still works here: their
// open session keeps selling. Who may sign in, open a till or approve is
// identity.EmploymentWorksTill.
func employeeActiveForPOSLogin(employmentStatus string) bool {
	switch strings.ToLower(strings.TrimSpace(employmentStatus)) {
	case "", "active":
		return true
	case "terminated", "resigned", "deleted", "deactivated":
		return false
	default:
		return true
	}
}

// filterPosLoginEmployees returns HR employees eligible for POS terminal login (PIN/badge picker).
// An employee qualifies by a terminal staff HR.pos_role, or — when linked to a login — by that
// login's company role granting POS (linkedPOSAccess), the same rule PIN sign-in applies
// (auth verifyEmployeeAccess). Roles are assigned per company on the user, so a cashier's
// employee row usually has no pos_role at all.
func filterPosLoginEmployees(employees []types.Employee, linkedPOSAccess func(userID string) bool) []types.Employee {
	finalItems := make([]types.Employee, 0, len(employees))
	seenUsers := make(map[string]bool)

	for _, emp := range employees {
		if !identity.EmploymentWorksTill(emp.EmploymentStatus) {
			continue
		}

		dbPosRole := strings.TrimSpace(emp.POSRole)
		if !isPosTerminalStaffRole(dbPosRole) &&
			(emp.UserID == "" || linkedPOSAccess == nil || !linkedPOSAccess(emp.UserID)) {
			continue
		}

		if emp.UserID == "" {
			finalItems = append(finalItems, emp)
			continue
		}

		if seenUsers[emp.UserID] {
			continue
		}
		seenUsers[emp.UserID] = true

		emp.POSRole = dbPosRole
		finalItems = append(finalItems, emp)
	}

	return finalItems
}

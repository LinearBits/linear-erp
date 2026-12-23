package pluginkit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sync/atomic"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logResolveFailure(ctx context.Context, event, step, capability string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String("capability", capability),
		slog.String(logging.FieldFailureLocation, "Resolve"),
		slog.String(logging.FieldFailureStep, step),
	)
}

// enablementGateFunc decides whether capability may be resolved for the tenant
// carried in ctx.
type enablementGateFunc = func(ctx context.Context, capability string) error

// activeHost is the process-wide Host whose gates Resolve applies. The
// composition root installs it once at boot (SetActiveHost). With no active
// Host (unit tests that build a bare registry) Resolve runs gate-free.
var activeHost atomic.Pointer[Host]

// SetActiveHost installs h as the process-wide Host that Resolve consults for
// gate checks. Pass nil to clear (tests).
func SetActiveHost(h *Host) { activeHost.Store(h) }

// ActiveHost returns the Host installed via SetActiveHost, or nil.
func ActiveHost() *Host { return activeHost.Load() }

// SetEnablementGate installs the per-tenant capability gate on h.
func (h *Host) SetEnablementGate(gate enablementGateFunc) {
	if gate == nil {
		h.enablementGate.Store(nil)
		return
	}
	h.enablementGate.Store(&gate)
}

// ErrProviderDisabled is the cause of a resolve failure when the plugin that
// provides the capability is not enabled for the tenant in context, or is not
// running in this process at all (no tenant had it enabled at boot).
var ErrProviderDisabled = apperr.Forbidden("capability provider plugin is not enabled for this tenant")

// ErrRequiresNotDeclared is the cause of a resolve failure when the resolving
// plugin did not declare the capability in its manifest Requires or Uses.
var ErrRequiresNotDeclared = apperr.Forbidden("capability is not declared in the calling plugin's manifest")

// unavailableError reports that a capability's provider is not available to
// the tenant. It matches both ErrProviderDisabled (so HTTP maps it to 403) and
// plugincaps.ErrCapabilityUnavailable (so consumers of optional capabilities
// can skip the dependent step).
type unavailableError struct {
	capability string
	detail     string
}

func (e *unavailableError) Error() string {
	return fmt.Sprintf("capability %q is unavailable: %s", e.capability, e.detail)
}

func (e *unavailableError) Unwrap() []error {
	return []error{ErrProviderDisabled, plugincaps.ErrCapabilityUnavailable}
}

// Resolve looks up the service registered for capability and type-asserts it
// to T. It is called per use, never cached, so both gates see every call:
//
//   - the enablement gate denies a capability whose providing plugin is
//     disabled for the tenant in ctx (the error matches ErrProviderDisabled
//     and plugincaps.ErrCapabilityUnavailable);
//   - the requires gate denies a capability the resolving plugin (see
//     ForPlugin) did not declare in its manifest (ErrRequiresNotDeclared).
//
// A capability that is not registered resolves to the same unavailable error
// as a disabled provider: the providing module is not running in this process.
func Resolve[T any](ctx context.Context, reg ServiceRegistry, capability string) (T, error) {
	return resolve[T](ctx, reg, capability, false)
}

// ResolveToUndo is Resolve for taking back or finishing what the providing app
// did before: it answers also while the app is switched off, because nothing
// asks again when it is switched on. Never use it to start something new.
func ResolveToUndo[T any](ctx context.Context, reg ServiceRegistry, capability string) (T, error) {
	return resolve[T](ctx, reg, capability, true)
}

func resolve[T any](ctx context.Context, reg ServiceRegistry, capability string, alsoOff bool) (T, error) {
	var zero T
	if reg == nil {
		return zero, apperr.Internal(fmt.Sprintf("capability %q: no service registry", capability), nil)
	}
	h := activeHost.Load()
	if h != nil {
		if err := h.checkRequires(callerOf(reg), capability); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "resolve.requires_violation",
				slog.String("caller_plugin", callerOf(reg)),
				slog.String("capability", capability),
				slog.String(logging.FieldFailureLocation, "Resolve"),
				slog.String(logging.FieldFailureStep, "check_requires"),
			)
			return zero, fmt.Errorf("capability %q: %w", capability, err)
		}
		if gate := h.enablementGate.Load(); gate != nil && !alsoOff {
			if err := (*gate)(ctx, capability); err != nil {
				if errors.Is(err, ErrProviderDisabled) {
					return zero, &unavailableError{capability: capability, detail: "provider disabled"}
				}
				logResolveFailure(ctx, "resolve.enablement_gate_failed", "check_enablement_gate", capability, err)
				return zero, fmt.Errorf("capability %q: %w", capability, err)
			}
		}
	}
	svc, err := reg.Get(ctx, capability)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return zero, &unavailableError{capability: capability, detail: "not registered"}
		}
		logResolveFailure(ctx, "resolve.get_failed", "registry_get", capability, err)
		return zero, fmt.Errorf("capability %q: %w", capability, err)
	}
	typed, ok := svc.(T)
	if !ok {
		err := apperr.Internal(fmt.Sprintf("capability %q is %T, not %s", capability, svc, reflect.TypeFor[T]()), nil)
		logResolveFailure(ctx, "resolve.type_mismatch", "type_assert", capability, err)
		return zero, err
	}
	return typed, nil
}

// checkRequires reports ErrRequiresNotDeclared when caller is a plugin that
// did not declare capability in its manifest Requires, Uses or Provides. An
// empty caller is platform code (the composition root, platform services),
// which is not bound by a manifest.
func (h *Host) checkRequires(caller, capability string) error {
	if caller == "" {
		return nil
	}
	m, ok := h.byID[caller]
	if !ok {
		return fmt.Errorf("unknown plugin %q: %w", caller, ErrRequiresNotDeclared)
	}
	for _, list := range [][]Capability{m.Requires, m.Uses, m.Provides} {
		for _, c := range list {
			if string(c) == capability {
				return nil
			}
		}
	}
	return fmt.Errorf("plugin %q: %w", caller, ErrRequiresNotDeclared)
}

// CheckProviderEnabled returns ErrProviderDisabled when the plugin that provides
// capability is disabled for the tenant carried in ctx. Resolves without a
// tenant in ctx (boot, platform jobs before they scope to a tenant) pass.
// It decides as the route, entity and function gates and the apps list do
// (IsModuleEnabled): an optional app with no stored row is off everywhere,
// so the till does not apply promotions from an app the shop shows as off.
func CheckProviderEnabled(
	ctx context.Context,
	host *Host,
	enabled EnablementReader,
	reg ServiceRegistry,
	capability string,
) error {
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		return nil
	}
	origin, ok := reg.OriginPlugin(capability)
	if !ok {
		pid, ok := host.Provider(Capability(capability))
		if !ok {
			return nil
		}
		origin = pid
	}
	if origin == "workflow" {
		return nil
	}
	on, err := host.IsModuleEnabled(ctx, enabled, tenantID, origin)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "resolve.provider_enablement_failed",
			logging.ErrorAttr(err),
			slog.String("capability", capability),
			slog.String("provider_plugin", origin),
			slog.String("tenant_id", tenantID),
			slog.String(logging.FieldFailureLocation, "CheckProviderEnabled"),
			slog.String(logging.FieldFailureStep, "host_is_enabled"),
		)
		return apperr.ToHTTPError(err)
	}
	if !on {
		return ErrProviderDisabled
	}
	return nil
}

// CapabilityRef ties a capability name to the interface type callers expect to
// resolve from the registry. Using a typed ref avoids drifting the generic type
// and string capability ID apart at call sites.
type CapabilityRef[T any] string

var (
	AuthorizationCapability          = CapabilityRef[plugincaps.AuthorizationPort](plugincaps.CapAuthorization)
	UserLookupCapability             = CapabilityRef[plugincaps.UserLookupPort](plugincaps.CapUserLookup)
	UserWriteCapability              = CapabilityRef[plugincaps.UserWritePort](plugincaps.CapUserWrite)
	CustomerLookupCapability         = CapabilityRef[plugincaps.CustomerLookupPort](plugincaps.CapCustomerLookup)
	CatalogLookupCapability          = CapabilityRef[plugincaps.CatalogLookupPort](plugincaps.CapCatalogLookup)
	CatalogProductSnapshotCapability = CapabilityRef[plugincaps.CatalogProductSnapshotPort](plugincaps.CapCatalogProductSnapshot)
	POSLookupCapability              = CapabilityRef[plugincaps.POSLookupPort](plugincaps.CapPOSLookup)
	CustomerCreditCapability         = CapabilityRef[plugincaps.CustomerCreditPort](plugincaps.CapCustomerCredit)
	GiftCardCapability               = CapabilityRef[plugincaps.GiftCardPort](plugincaps.CapGiftCard)
	LoyaltyPointsCapability          = CapabilityRef[plugincaps.LoyaltyPointsPort](plugincaps.CapLoyaltyPoints)
	SystemLookupCapability           = CapabilityRef[plugincaps.SystemLookupPort](plugincaps.CapSystemLookup)
	HRLookupCapability               = CapabilityRef[plugincaps.HRLookupPort](plugincaps.CapHRLookup)
	HRCalendarCapability             = CapabilityRef[plugincaps.HRCalendarPort](plugincaps.CapHRCalendar)
	HRAttendanceCapability           = CapabilityRef[plugincaps.HRAttendancePort](plugincaps.CapHRAttendance)
	HRLeavingCapability              = CapabilityRef[plugincaps.HRLeavingPort](plugincaps.CapHRLeaving)
	CommissionPayrollCapability      = CapabilityRef[plugincaps.CommissionPayrollPort](plugincaps.CapCommissionPayroll)
	ReportsGenerationCapability      = CapabilityRef[plugincaps.ReportsGenerationPort](plugincaps.CapReportsGeneration)
	WebhooksDeliveryCapability       = CapabilityRef[plugincaps.WebhooksDeliveryPort](plugincaps.CapWebhooksDelivery)
	InventoryStockCapability         = CapabilityRef[plugincaps.InventoryPort](plugincaps.CapInventoryStock)
	InvoiceStockCapability           = CapabilityRef[plugincaps.InvoiceStockPort](plugincaps.CapInvoiceStock)
	InvoiceUnitsCapability           = CapabilityRef[plugincaps.InvoiceUnitsPort](plugincaps.CapInvoiceUnits)
	SalesOrderStockCapability        = CapabilityRef[plugincaps.SalesOrderStockPort](plugincaps.CapSalesOrderStock)
	OrderQuotesCapability            = CapabilityRef[plugincaps.OrderQuotePort](plugincaps.CapOrderQuotes)
	OnlineOrdersCapability           = CapabilityRef[plugincaps.OnlineOrderSalesPort](plugincaps.CapOnlineOrders)
	TicketBillingCapability          = CapabilityRef[plugincaps.SourceBillingPort](plugincaps.CapTicketBilling)
	BookingBillingCapability         = CapabilityRef[plugincaps.SourceBillingPort](plugincaps.CapBookingBilling)
	MembershipBillingCapability      = CapabilityRef[plugincaps.SourceBillingPort](plugincaps.CapMembershipBilling)
	MembershipTiersCapability        = CapabilityRef[plugincaps.MembershipTiersPort](plugincaps.CapMembershipTiers)
	InventoryLookupCapability        = CapabilityRef[plugincaps.InventoryLookupPort](plugincaps.CapInventoryLookup)
	POSSessionOpsCapability          = CapabilityRef[plugincaps.POSSessionOpsPort](plugincaps.CapPOSSessionOps)
	SalesPolicyCapability            = CapabilityRef[plugincaps.SalesPolicyPort](plugincaps.CapSalesPolicy)
	SalesCheckoutCapability          = CapabilityRef[plugincaps.SalesCheckoutPort](plugincaps.CapSalesCheckout)
	VisitDepositsCapability          = CapabilityRef[plugincaps.VisitDepositsPort](plugincaps.CapVisitDeposits)
	BookingRefundsCapability         = CapabilityRef[plugincaps.BookingRefundsPort](plugincaps.CapBookingRefunds)
	ReturnsProcessCapability         = CapabilityRef[plugincaps.ReturnsProcessPort](plugincaps.CapReturnsProcess)
	ReturnSettlementCapability       = CapabilityRef[plugincaps.ReturnSettlementPort](plugincaps.CapReturnSettlement)
	WorkflowCapability               = CapabilityRef[plugincaps.WorkflowExecutePort](plugincaps.CapWorkflow)
	FinancePostCapability            = CapabilityRef[plugincaps.FinancePostPort](plugincaps.CapFinancePost)
	JournalRequestsCapability        = CapabilityRef[plugincaps.JournalRequestsPort](plugincaps.CapJournalRequests)
	FinanceLookupCapability          = CapabilityRef[plugincaps.FinanceLookupPort](plugincaps.CapFinanceLookup)
	FinanceReceivablesCapability     = CapabilityRef[plugincaps.FinanceReceivablesPort](plugincaps.CapFinanceReceivables)
	DepositHoldingCapability         = CapabilityRef[plugincaps.DepositHoldingPort](plugincaps.CapDepositHolding)
	OrderDepositsCapability          = CapabilityRef[plugincaps.OrderDepositsPort](plugincaps.CapOrderDeposits)
	CurrencyExchangeCapability       = CapabilityRef[plugincaps.CurrencyExchangePort](plugincaps.CapCurrencyExchange)
	TaxCalculationCapability         = CapabilityRef[plugincaps.TaxCalculationPort](plugincaps.CapTaxCalculation)
	SalesLoyaltyCapability           = CapabilityRef[plugincaps.SalesLoyaltyPort](plugincaps.CapSalesLoyalty)
	SalesPricingCapability           = CapabilityRef[plugincaps.SalesPricingPort](plugincaps.CapSalesPricing)
	SalesPromotionsCapability        = CapabilityRef[plugincaps.SalesPromotionsPort](plugincaps.CapSalesPromotions)
	PromotionsLookupCapability       = CapabilityRef[plugincaps.PromotionsLookupPort](plugincaps.CapPromotionsLookup)
	SalesLookupCapability            = CapabilityRef[plugincaps.SalesLookupPort](plugincaps.CapSalesLookup)
	PurchasingLookupCapability       = CapabilityRef[plugincaps.PurchasingLookupPort](plugincaps.CapPurchasingLookup)
	PurchasingReceiveCapability      = CapabilityRef[plugincaps.PurchasingReceivePort](plugincaps.CapPurchasingReceive)
	InventoryTrackingCapability      = CapabilityRef[plugincaps.InventoryTrackingPort](plugincaps.CapInventoryTracking)
	AuthServiceCapability            = CapabilityRef[plugincaps.AuthServicePort](plugincaps.CapAuthService)
	AICapability                     = CapabilityRef[plugincaps.AIPort](plugincaps.CapAI)
	OIDCConfigCapability             = CapabilityRef[plugincaps.OIDCConfigPort](plugincaps.CapOIDCConfig)
	VendorLookupCapability           = CapabilityRef[plugincaps.VendorLookupPort](plugincaps.CapVendorLookup)
	BudgetingCapability              = CapabilityRef[plugincaps.BudgetingPort](plugincaps.CapBudgeting)
)

// ResolveCapability resolves a typed capability reference per call. See Resolve.
func ResolveCapability[T any](ctx context.Context, reg ServiceRegistry, capability CapabilityRef[T]) (T, error) {
	return Resolve[T](ctx, reg, string(capability))
}

// Port is a typed handle a module keeps for a cross-module capability. It
// holds no resolved service: Resolve looks the capability up on every call so
// the per-tenant enablement gate and the requires gate apply to each use.
type Port[T any] struct {
	reg ServiceRegistry
	ref CapabilityRef[T]
}

// NewPort returns a per-call handle for ref resolved through reg.
func NewPort[T any](reg ServiceRegistry, ref CapabilityRef[T]) Port[T] {
	return Port[T]{reg: reg, ref: ref}
}

// Resolve returns the capability's provider for this call. See Resolve.
func (p Port[T]) Resolve(ctx context.Context) (T, error) {
	return ResolveCapability(ctx, p.reg, p.ref)
}

// RegisterCapability registers a service under a typed capability reference.
// It panics when service does not implement the interface type tied to the ref.
func RegisterCapability[T any](reg ServiceRegistry, capability CapabilityRef[T], service any) {
	if reg == nil {
		panic("serviceregistry: nil registry")
	}
	typed, ok := service.(T)
	if !ok {
		var zero T
		panic(fmt.Sprintf("serviceregistry: capability %q expected %T, got %T", string(capability), zero, service))
	}
	reg.Register(string(capability), typed)
}

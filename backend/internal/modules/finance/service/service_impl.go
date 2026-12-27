package service

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"

	"github.com/LinearBits/linear-erp/internal/modules/finance/einvoice"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

func normalizeBudgetFiscalYear(data map[string]any) error {
	raw, exists := data["fiscal_year"]
	if !exists || raw == nil {
		return nil
	}
	var year string
	switch v := raw.(type) {
	case string:
		year = strings.TrimSpace(v)
	case int:
		year = strconv.Itoa(v)
	case int64:
		year = strconv.FormatInt(v, 10)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return apperr.Validation("fiscal_year must be a 4-digit year")
		}
		year = strconv.FormatInt(int64(v), 10)
	default:
		return apperr.Validation("fiscal_year must be a 4-digit year")
	}
	if len(year) != 4 || year[0] < '0' || year[0] > '9' || year[1] < '0' || year[1] > '9' || year[2] < '0' || year[2] > '9' || year[3] < '0' || year[3] > '9' {
		return apperr.Validation("fiscal_year must be a 4-digit year")
	}
	data["fiscal_year"] = year
	return nil
}

// DefaultService is the production implementation of the finance [Service].
type DefaultService struct {
	deps pluginkit.ServiceDeps
	*crud.CompositeService
	payments      *crud.BaseService[types.Payment]
	invoices      *crud.BaseService[types.Invoice]
	journals      *crud.BaseService[types.Journal]
	accounts      *crud.BaseService[types.ChartOfAccounts]
	budgets       *crud.BaseService[map[string]any]
	currencies    *crud.BaseService[types.Currency]
	exchangeRates *crud.BaseService[map[string]any]
	bankRules     *crud.BaseService[map[string]any]
	withholdings  *crud.BaseService[map[string]any]
	fiscalPeriods *crud.BaseService[map[string]any]
	authz         plugincaps.AuthorizationPort
	budgeting     plugincaps.BudgetingPort
	txMgr         db.TxManager
	cache         *cache.Store
	financeRepo   financerepo.FinanceRepository
	posOps        plugincaps.POSSessionOpsPort
	// drawerRefunds takes a voided settlement's cash back out of the POS
	// drawer, deferred on the outbox while POS is unreachable.
	drawerRefunds plugincaps.POSSessionOpsPort
	// invoiceStock ships an issued invoice's goods (inventory), deferred on the
	// outbox while inventory is unreachable so issuing never waits on supply.
	invoiceStock plugincaps.InvoiceStockPort
	taxCalc      plugincaps.TaxCalculationPort
	catalog      plugincaps.CatalogLookupPort
	// records opens an invoice for a caller, inside what their roles show.
	records *entityaccess.Service
	// einvoices takes the electronic invoices that are made.
	einvoices einvoice.Provider
	// registers says which warehouse a till stands in, for its cost center.
	registers func(context.Context) (plugincaps.POSRegistersPort, error)
	// actions asks the company's rules on what a job does by itself.
	actions *functions.Registry
}

// NewService constructs a finance [DefaultService] with double-entry accounting
// operations backed by the given repository and transaction manager.
func NewService(deps pluginkit.ServiceDeps, financeRepo financerepo.FinanceRepository) Service {
	// Entity hooks below close over svc, which is assigned once constructed.
	var svc *DefaultService
	// The journal composite is the service's embedded CRUD base. Generic Void
	// is disabled: it bypasses these hooks; voiding goes through a status
	// update, which checks the period.
	journalCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:     "JournalEntry",
		Module:         "finance",
		EventCreated:   events.JournalCreated,
		EnableRevision: true,
		NoVoidable:     true,
		// A posted journal whose ledger lines failed to write must not be
		// saved: the header would claim a posting the ledger never got.
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			return svc.journalBeforeCreate(ctx, data)
		},
		NormalizeUpdate: func(ctx context.Context, _ string, patch map[string]any) error {
			return svc.journalNormalizeUpdate(ctx, patch)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.journalBeforeUpdate(ctx, id, data)
		},
		AfterUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.journalAfterUpdate(ctx, id, data)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc.journalBeforeDelete(ctx, id)
		},
	}, deps)

	paymentCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "Payment",
		Module:     "finance",
		// A payment recorded without a status was received: it is completed and journaled.
		DefaultStatus: "completed",
		StatusEvents: map[string]events.Type{
			"failed":   events.PaymentFailed,
			"refunded": events.PaymentRefunded,
		},
		Validators: append(
			crud.RequireFields("amount"),
			crud.Validator(crud.TagValidator{Tags: map[string]string{
				"amount": "gt=0",
			}}),
		),
		NormalizeCreate: func(_ context.Context, data map[string]any) error {
			return setGenericPaymentDirection(data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, patch map[string]any) error {
			if err := svc.nameWithholdingFields(ctx, id, patch); err != nil {
				return err
			}
			if _, ok := patch["payment_type"]; ok {
				return setGenericPaymentDirection(patch)
			}
			delete(patch, "direction")
			return nil
		},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			return svc.paymentBeforeCreate(ctx, data)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.paymentBeforeUpdate(ctx, id, data)
		},
		AfterCreate: func(ctx context.Context, data map[string]any) error {
			id := crud.Stringify(data["id"])
			if err := svc.paymentAfterSave(ctx, id); err != nil {
				return err
			}
			return svc.announceProviderReceipt(ctx, id)
		},
		AfterUpdate: func(ctx context.Context, id string, _ map[string]any) error {
			return svc.paymentAfterSave(ctx, id)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc.paymentBeforeDelete(ctx, id)
		},
		EnableRevision: true,
	}, deps)

	invoiceCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:    "Invoice",
		Module:        "finance",
		DefaultStatus: "draft",
		// invoice.paid (bill.paid for a supplier bill) is published by the
		// allocation that marks the invoice paid (setInvoiceSettlement), and
		// invoice.created / bill.issued by ProcessInvoiceAccounting, so neither
		// is set here.
		StatusEvents: map[string]events.Type{
			"voided":    events.InvoiceVoided,
			"cancelled": events.InvoiceVoided,
		},
		// Generic Void would skip the journal reversal in BeforeUpdate.
		NoVoidable: true,
		NormalizeCreate: func(ctx context.Context, data map[string]any) error {
			if err := invoiceRevenueRecognitionNormalizeCreate(data); err != nil {
				return err
			}
			return svc.invoiceNormalizeCreate(ctx, data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, patch map[string]any) error {
			if err := svc.invoiceRevenueRecognitionNormalizeUpdate(ctx, id, patch); err != nil {
				return err
			}
			return svc.invoiceNormalizeUpdate(ctx, id, patch)
		},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			// Checked on create only: update validators see the whole stored
			// row.
			if err := invoicePartyValidator(ctx, data); err != nil {
				return err
			}
			return svc.guardCreditedInvoice(ctx, crud.Stringify(data["id"]), data)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := svc.guardSaleInvoiceUpdate(ctx, id, data); err != nil {
				return err
			}
			if err := svc.guardIssuedInvoiceStatus(ctx, id, data); err != nil {
				return err
			}
			if err := svc.guardCreditedInvoice(ctx, id, data); err != nil {
				return err
			}
			if err := svc.invoiceBeforeVoid(ctx, id, data); err != nil {
				return err
			}
			return svc.revenueScheduleBeforeVoid(ctx, id, data)
		},
		AfterCreate: func(ctx context.Context, data map[string]any) error {
			if err := svc.invoiceAfterSave(ctx, crud.Stringify(data["id"])); err != nil {
				return err
			}
			return svc.revenueScheduleAfterSave(ctx, crud.Stringify(data["id"]), data, true)
		},
		AfterUpdate: func(ctx context.Context, id string, patch map[string]any) error {
			if err := svc.invoiceAfterSave(ctx, id); err != nil {
				return err
			}
			return svc.revenueScheduleAfterSave(ctx, id, patch, false)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc.invoiceBeforeDelete(ctx, id)
		},
		EnableRevision: true,
	}, deps)

	svc = &DefaultService{
		deps:             deps,
		records:          entityaccess.FromDeps(deps),
		einvoices:        einvoice.Download{},
		CompositeService: journalCS,
		payments:         crud.NewBaseService[types.Payment](paymentCS),
		invoices:         crud.NewBaseService[types.Invoice](invoiceCS),
		journals:         crud.NewBaseService[types.Journal](journalCS),
		accounts: crud.NewBaseServiceFromDeps[types.ChartOfAccounts](
			crud.EntityConfig{
				EntityName:     "Account",
				Module:         "finance",
				Validators:     crud.RequireFields("account_code", "account_name"),
				EnableRevision: true,
				BeforeCreate: func(_ context.Context, data map[string]any) error {
					return checkAccountSubtype(data)
				},
				BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
					return svc.accountBeforeUpdate(ctx, id, data)
				},
				BeforeDelete: func(ctx context.Context, id string) error {
					return svc.accountBeforeDelete(ctx, id)
				},
			},
			deps,
		),
		budgets: crud.NewBaseServiceFromDeps[map[string]any](
			crud.EntityConfig{
				EntityName:     "Budget",
				Module:         "finance",
				EnableRevision: true,
				Validators:     crud.RequireFields("name", "fiscal_year"),
				BeforeCreate: func(_ context.Context, data map[string]any) error {
					return normalizeBudgetFiscalYear(data)
				},
				BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
					return normalizeBudgetFiscalYear(data)
				},
			},
			deps,
		),
		currencies: crud.NewBaseServiceFromDeps[types.Currency](
			crud.EntityConfig{
				EntityName:     "Currency",
				Module:         "finance",
				Validators:     crud.RequireFields("code", "name"),
				EnableRevision: true,
			},
			deps,
		),
		exchangeRates: newExchangeRateService(deps),
		bankRules:     newBankRuleService(deps, func() *DefaultService { return svc }),
		withholdings:  newWithholdingTypeService(deps, func() *DefaultService { return svc }),
		fiscalPeriods: newFiscalPeriodService(deps),
		authz:         pluginkit.AuthorizationFromRegistry(deps.Registry),
		budgeting:     pluginkit.BudgetingFromRegistry(deps.Registry),
		txMgr:         deps.TxMgr,
		cache:         cache.New(deps.Redis),
		financeRepo:   financeRepo,
		posOps:        pluginkit.POSSessionOpsFromRegistry(deps.Registry),
		drawerRefunds: stockpost.DeferringRegisterCash(deps.Registry, deps.Outbox),
		invoiceStock:  stockpost.DeferringInvoiceStock(deps.Registry, deps.Outbox),
		taxCalc:       pluginkit.TaxCalculationFromRegistry(deps.Registry),
		catalog:       pluginkit.CatalogLookupFromRegistry(deps.Registry),
		registers:     pluginkit.NewPort(deps.Registry, pluginkit.POSRegistersCapability).Resolve,
		actions:       functions.NewRegistry(),
	}

	approvalchain.RegisterOutcome(approvalchain.RecordExpense, svc.applyExpenseChainOutcome)
	svc.registerBillApprovalOutcome()
	svc.registerPaymentApprovalOutcomes()
	svc.registerJournalApprovalOutcome()
	return svc
}

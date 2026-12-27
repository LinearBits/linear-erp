package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DefaultService is the production implementation of the sales [types.Service].
type DefaultService struct {
	deps pluginkit.ServiceDeps
	*crud.CompositeService
	sales            *crud.BaseService[types.Sale]
	priceLists       *crud.BaseService[types.PriceList]
	receiptTemplates *crud.BaseService[types.ReceiptTemplate]
	coupons          *crud.BaseService[types.Coupon]
	quotations       *crud.CompositeService
	salesOrders      *crud.CompositeService
	salesDeliveries  *crud.CompositeService
	salesRepo        saleStore
	metricsRepo      documentMetricsStore
	txMgr            db.TxManager
	outbox           events.OutboxWriter // return.completed is enqueued in the return's transaction
	pricing          *PricingEngine
	promos           *PromotionEngine
	customerLookup   plugincaps.CustomerLookupPort
	catalogLookup    plugincaps.CatalogLookupPort
	posLookup        plugincaps.POSLookupPort
	inventoryLookup  plugincaps.InventoryLookupPort
	inventoryWrite   plugincaps.InventoryPort
	financeLookup    plugincaps.FinanceLookupPort
	customerCredit   plugincaps.CustomerCreditPort
	giftCards        plugincaps.GiftCardPort
	loyaltyPoints    plugincaps.LoyaltyPointsPort
	financePost      plugincaps.FinancePostPort
	receivables      plugincaps.FinanceReceivablesPort
	// taxCalc is lazily resolved from CapTaxCalculation on first use (sync.Once
	// backed). Sales never imports the tax/finance module directly; it relies on
	// this port so the modules remain compile-time decoupled.
	taxCalc plugincaps.TaxCalculationPort
	posOps  plugincaps.POSSessionOpsPort
	auth    plugincaps.AuthorizationPort
	// receiptEngine renders the shared standard receipt; mailer sends it.
	receiptEngine templateengine.Engine
	mailer        receiptMailer
	// invoiceEmails keeps where each invoice's email stands; nil without a
	// database.
	invoiceEmails *salesrepo.InvoiceEmails
	// shareLinks keeps the links that show a document to its customer; nil
	// without a database.
	shareLinks *salesrepo.ShareLinks
	// layaways keeps what goods set aside at the till were agreed on; nil
	// without a database.
	layaways *salesrepo.Layaways
	// records opens the document a PDF is asked of; logos reads the logo on it.
	records *entityaccess.Service
	logos   *documents.Logos
	// orderInvoiceCreator builds the issued invoice for InvoiceSalesOrder.
	// Production uses the registered Invoice service. Tests set this so they
	// do not touch the process-wide CRUD registry.
	orderInvoiceCreator orderInvoiceCreator
}

// saleStore is the sales module's Postgres repository for sale rows.
type saleStore interface {
	CreateSaleWithItems(ctx context.Context, sale *types.Sale, items []types.SaleItem) error
}

// documentMetricsStore is the company-scoped sales-order and quotation list KPIs.
type documentMetricsStore interface {
	AggregateSalesOrderMetrics(ctx context.Context, tenantID, companyID string) (*types.DocumentListMetricsSnapshot, error)
	AggregateQuotationMetrics(ctx context.Context, tenantID, companyID string) (*types.DocumentListMetricsSnapshot, error)
}

// NewService constructs a sales [DefaultService] with transactional sale processing.
func NewService(deps pluginkit.ServiceDeps) Service {
	return newService(deps, salesrepo.NewRepository(deps.DB))
}

func newService(deps pluginkit.ServiceDeps, salesRepo saleStore) *DefaultService {
	repo := deps.CRUD

	audit := deps.Audit
	txMgr := deps.TxMgr
	outbox := deps.Outbox

	cs := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "Sale",
		Module:     "sales",
		// Checkout publishes SaleCreated itself. A generic create must not,
		// or commission and loyalty would accrue on a sale that never
		// moved stock, tenders, or the ledger.
		DefaultStatus: "completed",
		Validators: []crud.Validator{
			crud.RequiredFieldsValidator{Fields: []string{"tenant_id", "company_id", "customer_id", "total"}},
			crud.TagValidator{Tags: map[string]string{
				"total": "gt=0",
				"items": "required,min=1",
			}},
		},
		SearchFields:   []string{"id", "status", "customer_id"},
		EnableRevision: true,
		// Sales are financial records: checkout, VoidSale and ProcessReturn
		// own every money, stock and status change. The generic void would skip
		// the reversals, so it is disabled, and a generic update (workflow
		// nodes, revision rollback, bulk update) may only touch annotations.
		NoVoidable:      true,
		NormalizeCreate: rejectGenericSaleCreate,
		NormalizeUpdate: normalizeGenericSaleUpdate,
		EventPayload:    withoutCardNumbers,
	}, deps)
	cs.CRUDService.WithAudit(audit)

	customerLookup := pluginkit.CustomerLookupFromRegistry(deps.Registry)
	catalogLookup := pluginkit.CatalogLookupFromRegistry(deps.Registry)
	promotionsLookup := pluginkit.PromotionsLookupFromRegistry(deps.Registry)

	svc := &DefaultService{
		deps:             deps,
		CompositeService: cs,
		sales:            crud.NewBaseService[types.Sale](cs),
		priceLists:       newPriceListService(deps, repo),
		receiptTemplates: newReceiptTemplateService(deps, repo),
		coupons:          newCouponService(deps, repo),
		salesRepo:        salesRepo,
		txMgr:            txMgr,
		outbox:           outbox,
		pricing:          NewPricingEngine(repo, customerLookup, catalogLookup),
		promos:           NewPromotionEngine(repo, promotionsLookup, customerLookup).WithSegments(deps.Registry),
		customerLookup:   customerLookup,
		catalogLookup:    catalogLookup,
		posLookup:        pluginkit.POSLookupFromRegistry(deps.Registry),
		inventoryLookup:  pluginkit.InventoryLookupFromRegistry(deps.Registry),
		inventoryWrite:   pluginkit.InventoryStockFromRegistry(deps.Registry),
		financeLookup:    pluginkit.FinanceLookupFromRegistry(deps.Registry),
		customerCredit:   pluginkit.CustomerCreditFromRegistry(deps.Registry),
		giftCards:        pluginkit.GiftCardFromRegistry(deps.Registry),
		loyaltyPoints:    pluginkit.LoyaltyPointsFromRegistry(deps.Registry),
		financePost:      journalpost.DeferringPost(deps.Registry, deps.Outbox),
		receivables:      pluginkit.FinanceReceivablesFromRegistry(deps.Registry),
		taxCalc:          pluginkit.TaxCalculationFromRegistry(deps.Registry),
		posOps:           pluginkit.POSSessionOpsFromRegistry(deps.Registry),
		auth:             pluginkit.AuthorizationFromRegistry(deps.Registry),
		receiptEngine:    templateengine.NewHandlebarsEngine(templateengine.NewPartialRegistry()),
		records:          entityaccess.FromDeps(deps),
		logos:            documents.NewLogos(deps.Config),
		invoiceEmails:    salesrepo.NewInvoiceEmails(deps.DB, deps.TxMgr),
		shareLinks:       salesrepo.NewShareLinks(deps.DB),
		layaways:         salesrepo.NewLayaways(deps.DB),
	}
	if deps.EmailSvc != nil {
		svc.mailer = deps.EmailSvc
	}
	svc.promos.linePrice = func(ctx context.Context, req types.ResolvePriceRequest) (float64, error) {
		resolved, err := svc.resolvePriceWithLogic(ctx, req)
		if err != nil {
			return 0, err
		}
		return resolved.FinalPrice.InexactFloat64(), nil
	}
	svc.quotations, svc.salesOrders = NewSalesDocumentServices(deps, catalogLookup, svc.taxCalc, svc.refuseQuotationPrices, svc.salesOrderConfirmGate, svc.salesOrderStockMove, svc.salesDocumentListPrice)
	svc.salesDeliveries = newSalesDeliveryService(deps)
	approvalchain.RegisterOutcome(approvalchain.RecordSalesOrder, svc.applySalesOrderApprovalOutcome)
	return svc
}

// genericSaleUpdateFields are the only Sale fields a generic update may write.
var genericSaleUpdateFields = map[string]struct{}{
	"notes": {}, "tags": {},
}

// genericSaleUpdateIgnored are bookkeeping keys generic writers attach to
// every patch; they carry no business change.
var genericSaleUpdateIgnored = map[string]struct{}{
	"id": {}, "tenant_id": {}, "company_id": {}, "updated_at": {}, "updated_by": {}, "updated_by_id": {}, "version": {},
}

func rejectGenericSaleCreate(context.Context, map[string]any) error {
	return apperr.Forbidden("a sale can only be created through checkout")
}

func normalizeGenericSaleUpdate(_ context.Context, _ string, data map[string]any) error {
	for key := range data {
		if strings.HasPrefix(key, "__") {
			continue
		}
		if _, ok := genericSaleUpdateIgnored[key]; ok {
			delete(data, key)
			continue
		}
		if _, ok := genericSaleUpdateFields[key]; !ok {
			return apperr.Forbidden("sale field " + key + " can only change through checkout, void or return processing")
		}
	}
	return nil
}

// --- Typed interface ---

func (s *DefaultService) PriceLists() crud.Service {
	return s.priceLists
}

func (s *DefaultService) ReceiptTemplates() crud.Service {
	return s.receiptTemplates
}

func (s *DefaultService) Coupons() crud.Service {
	return s.coupons
}

func (s *DefaultService) SaleItems() crud.Service {
	return newSaleItemService(s.deps)
}

func (s *DefaultService) SalePromotionClaims() crud.Service {
	return newSalePromotionClaimService(s.deps)
}

func (s *DefaultService) CouponRedemptions() crud.Service {
	return newCouponRedemptionService(s.deps)
}

func (s *DefaultService) SaleReceipts() crud.Service {
	return newSaleReceiptService(s.deps)
}

func (s *DefaultService) Quotations() crud.Service {
	return s.quotations
}

// SalesDeliveries reads the deliveries of sales orders; their functions write
// them.
func (s *DefaultService) SalesDeliveries() crud.Service {
	return s.salesDeliveries
}

func (s *DefaultService) SalesOrders() crud.Service {
	return s.salesOrders
}

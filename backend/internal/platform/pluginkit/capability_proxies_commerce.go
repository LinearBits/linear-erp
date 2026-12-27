package pluginkit

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CustomerCreditFromRegistry returns a CustomerCreditPort that resolves CapCustomerCredit through registry
// on every call.
func CustomerCreditFromRegistry(registry ServiceRegistry) plugincaps.CustomerCreditPort {
	return &customerCreditProxy{resolve: NewPort(registry, CustomerCreditCapability).Resolve}
}

type customerCreditProxy struct {
	resolve func(context.Context) (plugincaps.CustomerCreditPort, error)
}

func (p *customerCreditProxy) IssueStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.IssueStoreCredit(ctx, req)
}

func (p *customerCreditProxy) RedeemStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.RedeemStoreCredit(ctx, req)
}

var _ plugincaps.CustomerCreditPort = (*customerCreditProxy)(nil)

// GiftCardFromRegistry returns a GiftCardPort that resolves CapGiftCard through registry
// on every call.
func GiftCardFromRegistry(registry ServiceRegistry) plugincaps.GiftCardPort {
	return &giftCardProxy{resolve: NewPort(registry, GiftCardCapability).Resolve}
}

type giftCardProxy struct {
	resolve func(context.Context) (plugincaps.GiftCardPort, error)
}

func (p *giftCardProxy) ChargeByID(ctx context.Context, tenantID string, companyID string, cardID string, redemptionToken string, amount float64, referenceType string, referenceID string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.ChargeByID(ctx, tenantID, companyID, cardID, redemptionToken, amount, referenceType, referenceID)
}

func (p *giftCardProxy) RefundCharges(ctx context.Context, tenantID string, companyID string, referenceType string, referenceID string) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.RefundCharges(ctx, tenantID, companyID, referenceType, referenceID)
}

func (p *giftCardProxy) IssueCard(ctx context.Context, req plugincaps.GiftCardIssueRequest) (*plugincaps.GiftCardIssueResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.IssueCard(ctx, req)
}

func (p *giftCardProxy) VoidIssue(ctx context.Context, tenantID string, companyID string, referenceType string, referenceID string) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.VoidIssue(ctx, tenantID, companyID, referenceType, referenceID)
}

var _ plugincaps.GiftCardPort = (*giftCardProxy)(nil)

// LoyaltyPointsFromRegistry returns a LoyaltyPointsPort that resolves CapLoyaltyPoints through registry
// on every call.
func LoyaltyPointsFromRegistry(registry ServiceRegistry) plugincaps.LoyaltyPointsPort {
	return &loyaltyPointsProxy{resolve: NewPort(registry, LoyaltyPointsCapability).Resolve}
}

type loyaltyPointsProxy struct {
	resolve func(context.Context) (plugincaps.LoyaltyPointsPort, error)
}

func (p *loyaltyPointsProxy) AwardPoints(ctx context.Context, tenantID string, customerID string, points float64, referenceType string, referenceID string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.AwardPoints(ctx, tenantID, customerID, points, referenceType, referenceID)
}

func (p *loyaltyPointsProxy) RedeemPoints(ctx context.Context, tenantID string, customerID string, points float64, referenceType string, referenceID string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.RedeemPoints(ctx, tenantID, customerID, points, referenceType, referenceID)
}

func (p *loyaltyPointsProxy) ReverseSale(ctx context.Context, tenantID string, companyID string, customerID string, saleID string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.ReverseSale(ctx, tenantID, companyID, customerID, saleID)
}

func (p *loyaltyPointsProxy) RestoreReturnPoints(ctx context.Context, tenantID string, companyID string, customerID string, saleID string, returnID string, points float64) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.RestoreReturnPoints(ctx, tenantID, companyID, customerID, saleID, returnID, points)
}

func (p *loyaltyPointsProxy) QuoteEarn(ctx context.Context, tenantID string, companyID string, customerID string, earnable float64, channel string) (plugincaps.LoyaltyEarnQuote, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.LoyaltyEarnQuote{}, err
	}
	return port.QuoteEarn(ctx, tenantID, companyID, customerID, earnable, channel)
}

var _ plugincaps.LoyaltyPointsPort = (*loyaltyPointsProxy)(nil)

// POSLookupFromRegistry returns a POSLookupPort that resolves CapPOSLookup through registry
// on every call.
func POSLookupFromRegistry(registry ServiceRegistry) plugincaps.POSLookupPort {
	return &posLookupProxy{resolve: NewPort(registry, POSLookupCapability).Resolve}
}

type posLookupProxy struct {
	resolve func(context.Context) (plugincaps.POSLookupPort, error)
}

func (p *posLookupProxy) IncrementSessionTotals(ctx context.Context, tenantID string, companyID string, sessionID string, total float64, count int, cashDelta float64, cardDelta float64, mobileDelta float64) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.IncrementSessionTotals(ctx, tenantID, companyID, sessionID, total, count, cashDelta, cardDelta, mobileDelta)
}

func (p *posLookupProxy) AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.SaleSession{}, err
	}
	return port.AuthorizeSaleSession(ctx, sessionID, queuedAt)
}

func (p *posLookupProxy) AdjustSessionTotalsForVoid(ctx context.Context, tenantID string, companyID string, sessionID string, saleTotal float64, cashDelta float64, cardDelta float64, mobileDelta float64) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.AdjustSessionTotalsForVoid(ctx, tenantID, companyID, sessionID, saleTotal, cashDelta, cardDelta, mobileDelta)
}

func (p *posLookupProxy) AddSessionRefund(ctx context.Context, tenantID string, companyID string, sessionID string, amount float64) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.AddSessionRefund(ctx, tenantID, companyID, sessionID, amount)
}

func (p *posLookupProxy) GetRegister(ctx context.Context, registerID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetRegister(ctx, registerID)
}

func (p *posLookupProxy) IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.IncrementRegisterBalance(ctx, tenantID, companyID, registerID, delta)
}

var _ plugincaps.POSLookupPort = (*posLookupProxy)(nil)

// POSSessionOpsFromRegistry returns a POSSessionOpsPort that resolves CapPOSSessionOps through registry
// on every call.
func POSSessionOpsFromRegistry(registry ServiceRegistry) plugincaps.POSSessionOpsPort {
	return &posSessionOpsProxy{resolve: NewPort(registry, POSSessionOpsCapability).Resolve}
}

type posSessionOpsProxy struct {
	resolve func(context.Context) (plugincaps.POSSessionOpsPort, error)
}

func (p *posSessionOpsProxy) AdjustRegisterCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.AdjustRegisterCash(ctx, req)
}

var _ plugincaps.POSSessionOpsPort = (*posSessionOpsProxy)(nil)

// PromotionsLookupFromRegistry returns a PromotionsLookupPort that resolves CapPromotionsLookup through registry
// on every call.
func PromotionsLookupFromRegistry(registry ServiceRegistry) plugincaps.PromotionsLookupPort {
	return &promotionsLookupProxy{resolve: NewPort(registry, PromotionsLookupCapability).Resolve}
}

type promotionsLookupProxy struct {
	resolve func(context.Context) (plugincaps.PromotionsLookupPort, error)
}

func (p *promotionsLookupProxy) ListPromotions(ctx context.Context, filters map[string]any, limit int32, offset int32) ([]map[string]any, int64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListPromotions(ctx, filters, limit, offset)
}

var _ plugincaps.PromotionsLookupPort = (*promotionsLookupProxy)(nil)

// SalesLoyaltyFromRegistry returns a SalesLoyaltyPort that resolves CapSalesLoyalty through registry
// on every call.
func SalesLoyaltyFromRegistry(registry ServiceRegistry) plugincaps.SalesLoyaltyPort {
	return &salesLoyaltyProxy{resolve: NewPort(registry, SalesLoyaltyCapability).Resolve}
}

type salesLoyaltyProxy struct {
	resolve func(context.Context) (plugincaps.SalesLoyaltyPort, error)
}

func (p *salesLoyaltyProxy) ResolveLoyaltyContext(ctx context.Context, input map[string]any) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ResolveLoyaltyContext(ctx, input)
}

var _ plugincaps.SalesLoyaltyPort = (*salesLoyaltyProxy)(nil)

// SalesPricingFromRegistry returns a SalesPricingPort that resolves CapSalesPricing through registry
// on every call.
func SalesPricingFromRegistry(registry ServiceRegistry) plugincaps.SalesPricingPort {
	return &salesPricingProxy{resolve: NewPort(registry, SalesPricingCapability).Resolve}
}

type salesPricingProxy struct {
	resolve func(context.Context) (plugincaps.SalesPricingPort, error)
}

func (p *salesPricingProxy) GetProductBase(ctx context.Context, productID string) (float64, map[string]any, float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, nil, 0, err
	}
	return port.GetProductBase(ctx, productID)
}

func (p *salesPricingProxy) ResolveVariantCatalogPrice(ctx context.Context, product map[string]any, variantID string) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.ResolveVariantCatalogPrice(ctx, product, variantID)
}

func (p *salesPricingProxy) ApplyPriceList(ctx context.Context, productID string, customerID string, customerGroupID string, basePrice float64) (float64, string, bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, "", false, err
	}
	return port.ApplyPriceList(ctx, productID, customerID, customerGroupID, basePrice)
}

func (p *salesPricingProxy) ApplyPriceListWithContext(ctx context.Context, pricingCtx map[string]any, basePrice float64) (float64, string, bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, "", false, err
	}
	return port.ApplyPriceListWithContext(ctx, pricingCtx, basePrice)
}

func (p *salesPricingProxy) ApplyQuantityBreak(ctx context.Context, productID string, quantity float64, currentPrice float64) (float64, bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, false, err
	}
	return port.ApplyQuantityBreak(ctx, productID, quantity, currentPrice)
}

func (p *salesPricingProxy) ApplyCustomerDiscount(ctx context.Context, pricingCtx map[string]any, currentPrice float64) (float64, string, bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, "", false, err
	}
	return port.ApplyCustomerDiscount(ctx, pricingCtx, currentPrice)
}

var _ plugincaps.SalesPricingPort = (*salesPricingProxy)(nil)

// SalesPromotionsFromRegistry returns a SalesPromotionsPort that resolves CapSalesPromotions through registry
// on every call.
func SalesPromotionsFromRegistry(registry ServiceRegistry) plugincaps.SalesPromotionsPort {
	return &salesPromotionsProxy{resolve: NewPort(registry, SalesPromotionsCapability).Resolve}
}

type salesPromotionsProxy struct {
	resolve func(context.Context) (plugincaps.SalesPromotionsPort, error)
}

func (p *salesPromotionsProxy) MatchCartPromotions(ctx context.Context, input map[string]any) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.MatchCartPromotions(ctx, input)
}

func (p *salesPromotionsProxy) ApplyPromotions(ctx context.Context, req plugincaps.ApplyPromotionsRequest) (*plugincaps.ApplyPromotionsResponse, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ApplyPromotions(ctx, req)
}

func (p *salesPromotionsProxy) ListPriceLists(ctx context.Context, limit int) ([]map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListPriceLists(ctx, limit)
}

func (p *salesPromotionsProxy) ListPromotions(ctx context.Context, limit int) ([]map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListPromotions(ctx, limit)
}

func (p *salesPromotionsProxy) ListCoupons(ctx context.Context, limit int) ([]map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListCoupons(ctx, limit)
}

var _ plugincaps.SalesPromotionsPort = (*salesPromotionsProxy)(nil)

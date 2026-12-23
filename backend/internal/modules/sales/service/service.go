package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types" //nolint:depguard // BE-074: module facade — service may import same-module types
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Service defines the sales-module contract including transactional sale
// processing, voiding, customer due settlement, and sales analytics.
type Service interface {
	crud.Service

	PriceLists() crud.Service
	ReceiptTemplates() crud.Service
	Coupons() crud.Service
	SaleItems() crud.Service
	SalePromotionClaims() crud.Service
	CouponRedemptions() crud.Service
	SaleReceipts() crud.Service
	Quotations() crud.Service
	SalesOrders() crud.Service
	SalesDeliveries() crud.Service
	ParkedOrders() crud.Service
	ConvertQuotation(ctx context.Context, req ConvertQuotationRequest) (*ConvertQuotationResult, error)
	InvoiceSalesOrder(ctx context.Context, req InvoiceSalesOrderRequest) (*InvoiceSalesOrderResult, error)

	ProcessSaleTransaction(ctx context.Context, req types.ProcessSaleRequest) (*types.ProcessSaleResponse, error)
	VoidSale(ctx context.Context, req types.VoidSaleRequest) (*types.VoidSaleResponse, error)
	SettleCustomerDue(ctx context.Context, req types.SettleCustomerDueRequest) (*types.SettleCustomerDueResponse, error)
	GetRecentSales(ctx context.Context, req types.GetRecentSalesRequest) (*types.GetRecentSalesResponse, error)

	ResolvePrice(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error)
	ResolveBulkPrices(ctx context.Context, req types.ResolveBulkPricesRequest) (*types.ResolveBulkPricesResponse, error)
	ApplyPromotions(ctx context.Context, req types.ApplyPromotionsRequest) (*types.ApplyPromotionsResponse, error)
	CalculateLoyaltyPoints(
		ctx context.Context,
		req types.CalculateLoyaltyPointsRequest,
	) (*types.CalculateLoyaltyPointsResponse, error)
}

package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

type PosInitResponse struct {
	Success bool           `json:"success"`
	Data    PosInitPayload `json:"data"`
}

type ProductVariantsResponse struct {
	Success   bool             `json:"success"`
	ProductID string           `json:"product_id"`
	Variants  []ProductVariant `json:"variants"`
	Total     int              `json:"total"`
}

type PosInitPayload struct {
	Register                *Register        `json:"register"`
	Products                []Product        `json:"products"`
	Categories              []Category       `json:"categories"`
	Variants                []ProductVariant `json:"variants"`
	Customers               []Customer       `json:"customers"`
	Brands                  []Brand          `json:"brands"`
	PriceLists              []PriceList      `json:"priceLists"`
	Promotions              []Promotion      `json:"promotions"`
	Coupons                 []Coupon         `json:"coupons"`
	ProductsTotal           int64            `json:"products_total"`
	ProductsHasMore         bool             `json:"products_has_more"`
	ProductsMissingVariants []string         `json:"products_missing_variants"`
	Page                    int              `json:"page"`
	Size                    int              `json:"size"`
	VariantFetchComplete    bool             `json:"variant_fetch_complete"`
	ProductFetchComplete    bool             `json:"product_fetch_complete"`
	// StockWarehouseID is the warehouse whose stock the products and variants
	// carry: the register's, else the company's first.
	StockWarehouseID string `json:"stock_warehouse_id"`
}

type ResolveRegisterResponse struct {
	Success  bool      `json:"success"`
	Register *Register `json:"register"`
}

type PosUsersResponse struct {
	Success bool       `json:"success"`
	Items   []Employee `json:"items"`
	Total   int64      `json:"total"`
	Page    int        `json:"page"`
	Size    int        `json:"size"`
}

type SessionResponse struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenant_id"`
	CompanyID       string     `json:"company_id"`
	RegisterID      string     `json:"register_id"`
	CashierID       string     `json:"cashier_id"`
	CashierName     string     `json:"cashier_name,omitempty"`
	SessionNumber   string     `json:"session_number,omitempty"`
	Status          string     `json:"status"`
	OpenedAt        time.Time  `json:"opened_at"`
	ClosedAt        *time.Time `json:"closed_at,omitempty"`
	LastHeartbeat   *time.Time `json:"last_heartbeat,omitempty"`
	Stale           bool       `json:"stale,omitempty"`
	OpeningBalance  float64    `json:"opening_balance,omitempty"`
	ExpectedBalance float64    `json:"expected_balance,omitempty"`
	ClosingBalance  float64    `json:"closing_balance,omitempty"`
	TotalCash       float64    `json:"total_cash,omitempty"`
	TotalSales      float64    `json:"total_sales,omitempty"`
	DisplayBalance  float64    `json:"display_balance,omitempty"`
}

type OpenSessionResponse struct {
	Session *SessionResponse `json:"session"`
}

type GetSessionsResponse struct {
	Sessions []SessionResponse `json:"sessions"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	Size     int               `json:"size"`
}

type AdjustCashResponse struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	CompanyID    string    `json:"company_id"`
	RegisterID   string    `json:"register_id"`
	MovementType string    `json:"movement_type"`
	Amount       float64   `json:"amount"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}

func ToSessionResponse(m map[string]any) *SessionResponse {
	if m == nil {
		return nil
	}
	return &SessionResponse{
		ID:              crud.Stringify(m["id"]),
		TenantID:        crud.Stringify(m["tenant_id"]),
		CompanyID:       crud.Stringify(m["company_id"]),
		RegisterID:      crud.Stringify(m["register_id"]),
		CashierID:       crud.Stringify(m["cashier_id"]),
		CashierName:     crud.Stringify(m["cashier_name"]),
		SessionNumber:   crud.Stringify(m["session_number"]),
		Status:          crud.Stringify(m["status"]),
		OpenedAt:        crud.ToTime(m["opened_at"]),
		ClosedAt:        crud.ToTimePtr(m["closed_at"]),
		LastHeartbeat:   crud.ToTimePtr(m["last_heartbeat"]),
		Stale:           crud.ToBool(m["stale"]),
		OpeningBalance:  conv.ToFloat64(m["opening_balance"]),
		ExpectedBalance: conv.ToFloat64(m["expected_balance"]),
		ClosingBalance:  conv.ToFloat64(m["closing_balance"]),
		TotalCash:       conv.ToFloat64(m["total_cash"]),
		TotalSales:      conv.ToFloat64(m["total_sales"]),
	}
}

func ToAdjustCashResponse(m map[string]any) *AdjustCashResponse {
	if m == nil {
		return nil
	}
	return &AdjustCashResponse{
		ID:           crud.Stringify(m["id"]),
		TenantID:     crud.Stringify(m["tenant_id"]),
		CompanyID:    crud.Stringify(m["company_id"]),
		RegisterID:   crud.Stringify(m["register_id"]),
		MovementType: crud.Stringify(m["movement_type"]),
		Amount:       conv.ToFloat64(m["amount"]),
		Reason:       crud.Stringify(m["reason"]),
		CreatedAt:    crud.ToTime(m["created_at"]),
	}
}

type RecordActivityResponse struct {
	Success bool `json:"success"`
}

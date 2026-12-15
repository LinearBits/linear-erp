package testutil

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Option applies overrides to a factory-generated entity map.
type Option func(map[string]any)

// WithFields returns an Option that merges multiple fields.
func WithFields(fields map[string]any) Option {
	return func(m map[string]any) {
		for k, v := range fields {
			m[k] = v
		}
	}
}

func applyOptions(m map[string]any, opts []Option) map[string]any {
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// NewProduct returns a map representing a Product entity with reasonable defaults.
func NewProduct(opts ...Option) map[string]any {
	id := uuid.New().String()
	return applyOptions(map[string]any{
		"id":          id,
		"tenant_id":   "tenant-test",
		"company_id":  "company-test",
		"name":        fmt.Sprintf("Product %s", id[:8]),
		"sku":         fmt.Sprintf("SKU-%s", id[:8]),
		"price":       29.99,
		"cost_price":  15.00,
		"status":      "active",
		"category_id": "cat-default",
		"created_at":  time.Now(),
	}, opts)
}

// NewInvoice returns a map representing an Invoice entity with reasonable defaults.
func NewInvoice(opts ...Option) map[string]any {
	id := uuid.New().String()
	return applyOptions(map[string]any{
		"id":             id,
		"tenant_id":      "tenant-test",
		"company_id":     "company-test",
		"customer_id":    uuid.New().String(),
		"invoice_number": fmt.Sprintf("INV-%s", id[:8]),
		"total":          500.00,
		"amount_paid":    0.0,
		"status":         "unpaid",
		"due_date":       time.Now().AddDate(0, 0, 30).Format("2006-01-02"),
		"created_at":     time.Now(),
	}, opts)
}

// NewStockLevel returns a map representing a StockLevel entity with defaults.
func NewStockLevel(opts ...Option) map[string]any {
	id := uuid.New().String()
	return applyOptions(map[string]any{
		"id":               id,
		"tenant_id":        "tenant-test",
		"company_id":       "company-test",
		"product_id":       uuid.New().String(),
		"product_name":     fmt.Sprintf("Product %s", id[:8]),
		"quantity_on_hand": 100.0,
		"warehouse_id":     "wh-default",
		"created_at":       time.Now(),
	}, opts)
}

// NewTransactionLedger returns a map representing a TransactionLedger entry.
func NewTransactionLedger(opts ...Option) map[string]any {
	id := uuid.New().String()
	return applyOptions(map[string]any{
		"id":           id,
		"tenant_id":    "tenant-test",
		"company_id":   "company-test",
		"account_id":   uuid.New().String(),
		"account_name": "General",
		"account_type": "asset",
		"debit":        0.0,
		"credit":       0.0,
		"created_at":   time.Now(),
	}, opts)
}

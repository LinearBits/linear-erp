package types

import (
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// Payment and Invoice are the finance rows a sale writes through the CRUD
// port, in the shape the finance tables take them.

// Payment is the finance AR/AP journal payment (invoice settlement / supplier
// disbursement) and the only payment model.
type Payment struct {
	store.BaseModel
	PaymentType     string     `json:"payment_type"           db:"payment_type"`
	PaymentNumber   string     `json:"payment_number"         db:"payment_number"`
	PaidAt          *time.Time `json:"paid_at,omitempty"      db:"paid_at"`
	ReferenceType   string     `json:"reference_type"         db:"reference_type"`
	ReferenceID     string     `json:"reference_id"           db:"reference_id"`
	ReferenceNumber string     `json:"reference_number"       db:"reference_number"`
	CustomerID      string     `json:"customer_id"            db:"customer_id"`
	SupplierID      string     `json:"supplier_id"            db:"supplier_id"`
	PaymentMethod   string     `json:"payment_method"         db:"payment_method"`
	BankAccount     string     `json:"bank_account"           db:"bank_account"`
	Direction       string     `json:"direction"              db:"direction"`
	Status          string     `json:"status"                 db:"status"`
	Currency        string     `json:"currency"               db:"currency"`
	ExchangeRate    float64    `json:"exchange_rate,omitempty" db:"exchange_rate"`
	Amount          float64    `json:"amount"                 db:"amount"`
	Tags            []string   `json:"tags"                   db:"tags"`
	Notes           string     `json:"notes"                  db:"notes"`
	VoidedAt        *time.Time `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID      string     `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason      string     `json:"void_reason,omitempty"  db:"void_reason"`
	// RegisterID and SessionID are the till that took or gave the money; they
	// are kept in the row's payload.
	RegisterID string `json:"-" db:"-"`
	SessionID  string `json:"-" db:"-"`
}

type Invoice struct {
	store.BaseModel
	InvoiceNumber  string          `json:"invoice_number"         db:"invoice_number"`
	InvoiceType    string          `json:"invoice_type"           db:"invoice_type"`
	SaleID         string          `json:"sale_id"                db:"sale_id"`
	GoodsReceiptID string          `json:"goods_receipt_id"       db:"goods_receipt_id"`
	CustomerID     string          `json:"customer_id"            db:"customer_id"`
	CustomerName   string          `json:"customer_name"          db:"customer_name"`
	SupplierID     string          `json:"supplier_id"            db:"supplier_id"`
	SupplierName   string          `json:"supplier_name"          db:"supplier_name"`
	Status         string          `json:"status"                 db:"status"`
	PaymentStatus  string          `json:"payment_status"         db:"payment_status"`
	PaymentMethod  string          `json:"payment_method"         db:"payment_method"`
	Currency       string          `json:"currency"               db:"currency"`
	InvoiceDate    *time.Time      `json:"invoice_date,omitempty" db:"invoice_date"`
	IssuedAt       *time.Time      `json:"issued_at,omitempty" db:"issued_at"`
	PaidAt         *time.Time      `json:"paid_at,omitempty" db:"paid_at"`
	Subtotal       float64         `json:"subtotal"               db:"subtotal"`
	Tax            float64         `json:"tax"                    db:"tax"`
	Discount       float64         `json:"discount"               db:"discount"`
	Total          float64         `json:"total"                  db:"total"`
	AmountPaid     float64         `json:"amount_paid"            db:"amount_paid"`
	BalanceDue     float64         `json:"balance_due"            db:"balance_due"`
	Items          json.RawMessage `json:"items"                  db:"items"`
	// TaxBreakdown is the per-component multi-rate tax breakdown
	// ([]finance.TaxBreakdownItem) carried over from the originating sale (B-022).
	// It is not a typed DB column — db:"-" routes it into the invoices.raw_payload
	// JSONB under "tax_breakdown", mirroring Sale.TaxBreakdown (B-021). This avoids
	// a schema change while preserving the multi-rate breakdown the single Tax
	// float cannot represent.
	TaxBreakdown json.RawMessage `json:"tax_breakdown,omitempty" db:"-"`
	Tags         []string        `json:"tags"                   db:"tags"`
	Attachments  []string        `json:"attachments"            db:"attachments"`
	Notes        string          `json:"notes"                  db:"notes"`
	VoidedAt     *time.Time      `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID   string          `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason   string          `json:"void_reason,omitempty"  db:"void_reason"`
}

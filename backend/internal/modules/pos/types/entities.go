package types

import (
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Register struct {
	store.BaseModel
	Name                string  `json:"name"                     db:"name"`
	RegisterNumber      string  `json:"register_number"          db:"register_number"`
	WarehouseID         string  `json:"warehouse_id"             db:"warehouse_id"`
	Location            string  `json:"location"                 db:"location"`
	DeviceID            string  `json:"device_id"                db:"device_id"`
	Status              string  `json:"status"                   db:"status"`
	IsLocked            bool    `json:"is_locked"                db:"is_locked"`
	IsActive            bool    `json:"is_active"                db:"is_active"`
	AllowZeroStockSales bool    `json:"allow_zero_stock_sales"   db:"allow_zero_stock_sales"`
	OpeningBalance      float64 `json:"opening_balance"          db:"opening_balance"`
	// CurrentBalance is the drawer cash; nil when a blind closer may not read it.
	CurrentBalance         *float64        `json:"current_balance,omitempty" db:"current_balance"`
	Tags                   []string        `json:"tags"                     db:"tags"`
	ReceiptPrinterSettings json.RawMessage `json:"receipt_printer_settings" db:"receipt_printer_settings"`
	PriceListFilterMode    string          `json:"price_list_filter_mode"   db:"price_list_filter_mode"`
}

type CashierSession struct {
	store.BaseModel
	SessionNumber     string     `json:"session_number"           db:"session_number"`
	RegisterID        string     `json:"register_id"              db:"register_id"`
	RegisterName      string     `json:"register_name"            db:"register_name"`
	CashierID         string     `json:"cashier_id"               db:"cashier_id"`
	CashierName       string     `json:"cashier_name"             db:"cashier_name"`
	Status            string     `json:"status"                   db:"status"`
	OpeningBalance    float64    `json:"opening_balance"          db:"opening_balance"`
	ClosingBalance    float64    `json:"closing_balance"          db:"closing_balance"`
	ExpectedBalance   float64    `json:"expected_balance"         db:"expected_balance"`
	Variance          float64    `json:"variance"                 db:"variance"`
	TotalSales        float64    `json:"total_sales"              db:"total_sales"`
	TotalRefunds      float64    `json:"total_refunds"            db:"total_refunds"`
	TotalCard         float64    `json:"total_card"               db:"total_card"`
	TotalCash         float64    `json:"total_cash"               db:"total_cash"`
	TotalMobile       float64    `json:"total_mobile"             db:"total_mobile"`
	TotalTransactions int32      `json:"total_transactions"       db:"total_transactions"`
	Tags              []string   `json:"tags"                     db:"tags"`
	Notes             string     `json:"notes"                    db:"notes"`
	OpenedAt          *time.Time `json:"opened_at,omitempty"      db:"opened_at"`
	ClosedAt          *time.Time `json:"closed_at,omitempty"      db:"closed_at"`
	LastHeartbeat     *time.Time `json:"last_heartbeat,omitempty" db:"last_heartbeat"`
}

type CashMovement struct {
	store.BaseModel
	SessionID     string  `json:"session_id"     db:"session_id"`
	RegisterID    string  `json:"register_id"    db:"register_id"`
	CashierID     string  `json:"cashier_id"     db:"cashier_id"`
	CashierName   string  `json:"cashier_name"   db:"cashier_name"`
	MovementType  string  `json:"movement_type"  db:"movement_type"`
	Reason        string  `json:"reason"         db:"reason"`
	ReferenceType string  `json:"reference_type" db:"reference_type"`
	ReferenceID   string  `json:"reference_id"   db:"reference_id"`
	Amount        float64 `json:"amount"         db:"amount"`
	Notes         string  `json:"notes"          db:"notes"`
	// IdempotencyKey dedupes retries per register for terminal cash and per company for document cash.
	IdempotencyKey string `json:"idempotency_key,omitempty" db:"idempotency_key"`
	// Timestamp is when the cash moved, when recorded apart from created_at.
	Timestamp *time.Time `json:"timestamp,omitempty" db:"timestamp"`
}

type POSTerminalConfig struct {
	store.BaseModel
	ConfigName         string          `json:"config_name"           db:"config_name"`
	RegisterID         string          `json:"register_id"           db:"register_id"`
	EmployeeID         string          `json:"employee_id"           db:"employee_id"`
	LastUsedRegisterID string          `json:"last_used_register_id" db:"last_used_register_id"`
	DefaultCustomerID  string          `json:"default_customer_id"   db:"default_customer_id"`
	IdleTimeoutMinutes int32           `json:"idle_timeout_minutes"  db:"idle_timeout_minutes"`
	IsActive           bool            `json:"is_active"             db:"is_active"`
	FavoriteCategories []string        `json:"favorite_categories"   db:"favorite_categories"`
	FavoriteProducts   []string        `json:"favorite_products"     db:"favorite_products"`
	QuickActions       []string        `json:"quick_actions"         db:"quick_actions"`
	PaymentSettings    json.RawMessage `json:"payment_settings"      db:"payment_settings"`
	CartSettings       json.RawMessage `json:"cart_settings"         db:"cart_settings"`
}

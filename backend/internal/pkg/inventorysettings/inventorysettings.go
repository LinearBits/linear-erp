// Package inventorysettings reads and validates a company's stock and
// purchasing rules, saved in Settings → Inventory and Settings → Purchasing as
// system_settings rows of the "inventory" and "purchasing" categories.
//
// A company that never saved a value gets its default, which is how the
// product behaved before the setting existed. Readers never fail on a bad
// stored value: they keep the default. Validate is the save check.
package inventorysettings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Categories (system_settings.category).
const (
	InventoryCategory  = "inventory"
	PurchasingCategory = "purchasing"
)

// Inventory keys.
const (
	// KeyNegativeStock lets a sale take stock below zero. A product (or
	// variant) can still opt out with allow_negative_stock = false.
	KeyNegativeStock = "negative_stock"
	// KeyDefaultReorderLevel is the low-stock level of a product or variant
	// that has none of its own (0: such items are never low).
	KeyDefaultReorderLevel = "low_stock_threshold"
	// KeyReservationMinutes is how long a till cart holds the stock it shows.
	KeyReservationMinutes = "reservation_minutes"
	// KeyAdjustmentApprovalQty is the largest stock adjustment a stock clerk
	// posts without approval; above it the adjustment waits for a supervisor.
	KeyAdjustmentApprovalQty = "adjustment_approval_qty"
	// KeyBarcodePrefix starts the in-store barcodes the product editor makes.
	KeyBarcodePrefix = "barcode_prefix"
	// KeyWeightedBarcodePrefix starts the barcodes of weighed items.
	KeyWeightedBarcodePrefix = "weighted_barcode_prefix"
	// KeyBlindCounts hides the expected quantity of a stock count's lines
	// from whoever cannot approve counts, so counters count what they see.
	KeyBlindCounts = "blind_counts"
	// KeyLowStockAlertRoles are the roles the low-stock alert notifies when
	// its notify step names nobody; empty keeps today's recipient (the user
	// the run acts for).
	KeyLowStockAlertRoles = "low_stock_alert_roles"
)

// Purchasing keys.
const (
	// KeyAutoBillOnReceipt makes every goods receipt leave a draft supplier
	// bill for accounts payable to check.
	KeyAutoBillOnReceipt = "auto_bill_on_receipt"
	// KeyOverReceiptPct lets a receipt take up to this percent more than a
	// purchase order line ordered (goods sold by weight); 0 refuses any extra.
	KeyOverReceiptPct = "over_receipt_pct"
	// KeyDefaultWarehouse is the warehouse purchase orders and receipts go to
	// when they name none; empty means the company's default warehouse (its
	// oldest active one).
	KeyDefaultWarehouse = "default_warehouse_id"
	// KeyAutoDraftOrders drafts purchase orders each morning for what is
	// running low, one for each supplier and warehouse. Nothing is submitted.
	KeyAutoDraftOrders = "auto_draft_purchase_orders"
)

// Defaults and bounds.
const (
	DefaultReservationMinutes = 15
	MaxReservationMinutes     = 24 * 60
	MaxReorderLevel           = 1_000_000
	MaxAdjustmentApprovalQty  = 1_000_000
	DefaultWeightedPrefix     = "2"
	MaxOverReceiptPct         = 100.0
	MaxAlertRoles             = 10
)

var (
	barcodePrefixRe  = regexp.MustCompile(`^\d{1,8}$`)
	weightedPrefixRe = regexp.MustCompile(`^\d{1,2}$`)
	// A role code (manager, inventory_staff) or a custom role's id; a record id.
	roleRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	recordIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// Inventory is a company's stock rules.
type Inventory struct {
	NegativeStock bool
	// DefaultReorderLevel is 0 when off.
	DefaultReorderLevel float64
	ReservationMinutes  int
	// AdjustmentApprovalQty is 0 when the company never saved one: the
	// role's own limit applies.
	AdjustmentApprovalQty int
	BarcodePrefix         string
	WeightedBarcodePrefix string
	BlindCounts           bool
	// LowStockAlertRoles is nil when the company never chose any.
	LowStockAlertRoles []string
}

// Purchasing is a company's purchasing rules.
type Purchasing struct {
	AutoBillOnReceipt bool
	// OverReceiptPct is 0 when a receipt may not exceed the order.
	OverReceiptPct float64
	// DefaultWarehouseID is "" when the company's default warehouse applies.
	DefaultWarehouseID string
	AutoDraftOrders    bool
}

// DefaultInventory is what a company that never saved anything gets.
var DefaultInventory = Inventory{
	NegativeStock:         true,
	ReservationMinutes:    DefaultReservationMinutes,
	WeightedBarcodePrefix: DefaultWeightedPrefix,
}

// DefaultPurchasing is what a company that never saved anything gets.
var DefaultPurchasing = Purchasing{AutoBillOnReceipt: true}

// Lister lists entity rows (plugincaps.CRUDPort is one).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// ReadInventory reads the company's stock rules.
func ReadInventory(ctx context.Context, repo Lister, tenantID, companyID string) (Inventory, error) {
	out := DefaultInventory
	values, err := read(ctx, repo, tenantID, companyID, InventoryCategory)
	if err != nil {
		return DefaultInventory, err
	}
	for key, value := range values {
		if normalized, err := normalizeInventory(key, value); err == nil {
			out.apply(key, normalized)
		}
	}
	return out, nil
}

// ReadPurchasing reads the company's purchasing rules.
func ReadPurchasing(ctx context.Context, repo Lister, tenantID, companyID string) (Purchasing, error) {
	out := DefaultPurchasing
	values, err := read(ctx, repo, tenantID, companyID, PurchasingCategory)
	if err != nil {
		return DefaultPurchasing, err
	}
	for key, value := range values {
		normalized, err := normalizePurchasing(key, value)
		if err != nil {
			continue
		}
		switch key {
		case KeyAutoBillOnReceipt:
			out.AutoBillOnReceipt = normalized.(bool)
		case KeyOverReceiptPct:
			out.OverReceiptPct = normalized.(float64)
		case KeyDefaultWarehouse:
			out.DefaultWarehouseID = normalized.(string)
		case KeyAutoDraftOrders:
			out.AutoDraftOrders = normalized.(bool)
		}
	}
	return out, nil
}

func (s *Inventory) apply(key string, value any) {
	switch key {
	case KeyNegativeStock:
		s.NegativeStock = value.(bool)
	case KeyDefaultReorderLevel:
		s.DefaultReorderLevel = value.(float64)
	case KeyReservationMinutes:
		s.ReservationMinutes = value.(int)
	case KeyAdjustmentApprovalQty:
		s.AdjustmentApprovalQty = value.(int)
	case KeyBarcodePrefix:
		s.BarcodePrefix = value.(string)
	case KeyWeightedBarcodePrefix:
		s.WeightedBarcodePrefix = value.(string)
	case KeyBlindCounts:
		s.BlindCounts = value.(bool)
	case KeyLowStockAlertRoles:
		s.LowStockAlertRoles = value.([]string)
	}
}

// read returns the decoded setting values of one category for a company.
func read(ctx context.Context, repo Lister, tenantID, companyID, category string) (map[string]any, error) {
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || repo == nil {
		return nil, nil
	}
	filters := map[string]any{"category": category, "company_id": companyID, "__skip_total": true}
	if tenantID = strings.TrimSpace(tenantID); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	out := map[string]any{}
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := repo.List(ctx, "SystemSetting", filters, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key, _ := row["setting_key"].(string)
			if key = strings.TrimSpace(key); key != "" {
				out[key] = JSONValue(row["setting_value"])
			}
		}
		if len(rows) < int(pageSize) {
			return out, nil
		}
	}
}

// Validate checks a value saved for a key of the inventory or purchasing
// category; keys this package does not know are refused, so the page can
// only save settings something reads.
func Validate(category, key string, raw any) error {
	value := JSONValue(raw)
	switch category {
	case InventoryCategory:
		_, err := normalizeInventory(key, value)
		return err
	case PurchasingCategory:
		_, err := normalizePurchasing(key, value)
		return err
	}
	return nil
}

func normalizeInventory(key string, value any) (any, error) {
	switch key {
	case KeyNegativeStock:
		return boolValue(value, "sell below zero stock")
	case KeyDefaultReorderLevel:
		n, ok := number(value)
		if !ok || n < 0 || n > MaxReorderLevel {
			return nil, fmt.Errorf("the default low-stock level must be a number from 0 to %d", MaxReorderLevel)
		}
		return n, nil
	case KeyReservationMinutes:
		n, ok := wholeNumber(value)
		if !ok || n < 1 || n > MaxReservationMinutes {
			return nil, fmt.Errorf("the till hold time must be whole minutes from 1 to %d", MaxReservationMinutes)
		}
		return n, nil
	case KeyAdjustmentApprovalQty:
		n, ok := wholeNumber(value)
		if !ok || n < 1 || n > MaxAdjustmentApprovalQty {
			return nil, fmt.Errorf("the adjustment approval limit must be a whole quantity from 1 to %d", MaxAdjustmentApprovalQty)
		}
		return n, nil
	case KeyBarcodePrefix:
		s, ok := value.(string)
		s = strings.TrimSpace(s)
		if !ok || (s != "" && !barcodePrefixRe.MatchString(s)) {
			return nil, fmt.Errorf("the barcode prefix must be 1 to 8 digits, or empty")
		}
		return s, nil
	case KeyWeightedBarcodePrefix:
		s, ok := value.(string)
		s = strings.TrimSpace(s)
		if !ok || !weightedPrefixRe.MatchString(s) {
			return nil, fmt.Errorf("the weighed-item prefix must be 1 or 2 digits")
		}
		return s, nil
	case KeyBlindCounts:
		return boolValue(value, "blind counts")
	case KeyLowStockAlertRoles:
		return roleList(value)
	}
	return nil, fmt.Errorf("unknown inventory setting %q", key)
}

// ErrBarcodePrefixesCollide is refused wherever the two prefixes are saved.
var ErrBarcodePrefixesCollide = errors.New("the barcode prefix and the weighed-item prefix cannot start alike: a code the shop prints would be read as a weighed item, or the other way round")

// IsBarcodePrefixKey reports the two settings CheckBarcodePrefixes compares.
func IsBarcodePrefixKey(key string) bool {
	return key == KeyBarcodePrefix || key == KeyWeightedBarcodePrefix
}

// CheckBarcodePrefixes refuses a company's in-store barcode prefix and its
// weighed-item prefix when one starts with the other: the till tells a
// weighed item by how its code starts, so a code printed by the shop under
// such a prefix would be read as a weight (or a weighed item as a product).
// An empty weighed-item prefix stands for the default; an empty barcode
// prefix collides with nothing.
func CheckBarcodePrefixes(barcodePrefix, weightedPrefix string) error {
	barcodePrefix, weightedPrefix = strings.TrimSpace(barcodePrefix), strings.TrimSpace(weightedPrefix)
	if weightedPrefix == "" {
		weightedPrefix = DefaultWeightedPrefix
	}
	if barcodePrefix == "" {
		return nil
	}
	if strings.HasPrefix(barcodePrefix, weightedPrefix) || strings.HasPrefix(weightedPrefix, barcodePrefix) {
		return ErrBarcodePrefixesCollide
	}
	return nil
}

func normalizePurchasing(key string, value any) (any, error) {
	switch key {
	case KeyAutoBillOnReceipt:
		return boolValue(value, "draft a bill for every receipt")
	case KeyAutoDraftOrders:
		return boolValue(value, "draft purchase orders each morning")
	case KeyDefaultWarehouse:
		s, ok := value.(string)
		s = strings.TrimSpace(s)
		if !ok || (s != "" && !recordIDRe.MatchString(s)) {
			return nil, fmt.Errorf("the default receiving warehouse must be a warehouse, or empty")
		}
		return s, nil
	case KeyOverReceiptPct:
		n, ok := number(value)
		if !ok || n < 0 || n > MaxOverReceiptPct || math.Round(n*100) != n*100 {
			return nil, fmt.Errorf("the over-receipt allowance must be a percent from 0 to 100 with at most two decimals")
		}
		return n, nil
	}
	return nil, fmt.Errorf("unknown purchasing setting %q", key)
}

// roleList reads a JSON list of role codes, de-duplicated in order.
func roleList(value any) (any, error) {
	list, ok := value.([]any)
	if !ok {
		strs, isStrs := value.([]string)
		if !isStrs {
			return nil, fmt.Errorf("low-stock alert roles must be a list of roles")
		}
		for _, r := range strs {
			list = append(list, r)
		}
	}
	if len(list) > MaxAlertRoles {
		return nil, fmt.Errorf("choose at most %d roles for low-stock alerts", MaxAlertRoles)
	}
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, v := range list {
		r, isText := v.(string)
		r = strings.TrimSpace(r)
		if !isText || !roleRe.MatchString(r) {
			return nil, fmt.Errorf("low-stock alert roles must be role codes")
		}
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out, nil
}

func boolValue(value any, label string) (any, error) {
	if b, ok := value.(bool); ok {
		return b, nil
	}
	return nil, fmt.Errorf("%s must be on or off", label)
}

func number(value any) (float64, bool) {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		n = f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func wholeNumber(value any) (int, bool) {
	n, ok := number(value)
	if !ok || n != math.Trunc(n) || math.Abs(n) > math.MaxInt32 {
		return 0, false
	}
	return int(n), true
}

// JSONValue decodes a setting_value column (jsonb) to a Go value. Rows saved
// from the settings page hold JSON text, so "2" and 2 both read as 2.
func JSONValue(raw any) any {
	var text []byte
	switch v := raw.(type) {
	case json.RawMessage:
		text = v
	case []byte:
		text = v
	case string:
		text = []byte(v)
	default:
		return raw
	}
	var decoded any
	if err := json.Unmarshal(text, &decoded); err != nil {
		return strings.TrimSpace(string(text))
	}
	if s, ok := decoded.(string); ok {
		// A value stored as a JSON string of JSON ("\"2\"" or "\"true\"").
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			if _, isText := inner.(string); isText {
				return inner
			}
			// "2" (a barcode prefix) stays text; "true" and 5 decode.
			if _, isNum := inner.(float64); isNum {
				return s
			}
			return inner
		}
	}
	return decoded
}

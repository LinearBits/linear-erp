package seed

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"
)

// notNullBoolDefaultFalse lists BOOLEAN NOT NULL DEFAULT FALSE columns. Merged seed JSON uses
// union keys across companies; sparse rows omit these fields and would otherwise write NULL.
var notNullBoolDefaultFalse = map[string]struct{}{
	"allow_credit":              {},
	"allow_zero_stock_sales":    {},
	"archived":                  {},
	"auto_renew":                {},
	"consent_data_processing":   {},
	"consent_marketing":         {},
	"converted_to_invoice":      {},
	"disable_system_offers":     {},
	"discrepancy_noted":         {},
	"is_active":                 {},
	"is_auto_generated":         {},
	"is_auto_save":              {},
	"is_base_unit":              {},
	"is_compound":               {},
	"is_core":                   {},
	"is_default":                {},
	"is_encrypted":              {},
	"is_fragile":                {},
	"is_global":                 {},
	"is_hazardous":              {},
	"is_locked":                 {},
	"is_mandatory":              {},
	"is_public":                 {},
	"is_read":                   {},
	"is_recurring":              {},
	"is_required":               {},
	"is_rollback":               {},
	"is_sample":                 {},
	"is_system":                 {},
	"is_system_account":         {},
	"is_system_role":            {},
	"is_system_template":        {},
	"is_system_user":            {},
	"is_tenant_admin":           {},
	"requires_age_verification": {},
	"requires_coupon_code":      {},
	"requires_signature":        {},
	"stackable":                 {},
	"track_batches":             {},
	"track_serial_numbers":      {},
	"use_in_variants":           {},
}

// notNullBoolDefaultTrue lists BOOLEAN NOT NULL DEFAULT TRUE columns for the same union-key case.
var notNullBoolDefaultTrue = map[string]struct{}{
	"allow_negative_stock": {},
	"available_in_pos":     {},
	"is_purchasable":       {},
	"is_sellable":          {},
	"show_barcode":         {},
	"show_cashier_name":    {},
	"show_company_logo":    {},
	"show_customer_info":   {},
	"show_tax_breakdown":   {},
	"track_inventory":      {},
}

// buildUpsertSQL constructs an INSERT ... ON CONFLICT DO UPDATE (or DO NOTHING) statement.
func buildUpsertSQL(quotedTable string, quotedCols, placeholders, updates []string, keyColumn ...string) string {
	key := "id"
	if len(keyColumn) > 0 {
		key = keyColumn[0]
	}
	conflictTarget := key
	if key != "id" {
		conflictTarget = quoteSeedIdent(key)
	}
	if len(updates) == 0 {
		return pgkit.FormatSQL("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO NOTHING",
			pgkit.LiteralSQL(quotedTable), pgkit.LiteralSQL(strings.Join(quotedCols, ", ")), pgkit.LiteralSQL(strings.Join(placeholders, ", ")), pgkit.LiteralSQL(conflictTarget)).SQL()
	}
	return pgkit.FormatSQL("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO UPDATE SET %s",
		pgkit.LiteralSQL(quotedTable), pgkit.LiteralSQL(strings.Join(quotedCols, ", ")), pgkit.LiteralSQL(strings.Join(placeholders, ", ")), pgkit.LiteralSQL(conflictTarget), pgkit.LiteralSQL(strings.Join(updates, ", "))).SQL()
}

// buildInsertOnlySQL inserts a row only when its key is not there yet:
// rerunning it never changes a row a database already has, and a clash on
// any other unique key still fails the run.
func buildInsertOnlySQL(quotedTable string, quotedCols, placeholders []string, keyColumn string) string {
	return pgkit.FormatSQL("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO NOTHING",
		pgkit.LiteralSQL(quotedTable), pgkit.LiteralSQL(strings.Join(quotedCols, ", ")), pgkit.LiteralSQL(strings.Join(placeholders, ", ")), pgkit.LiteralSQL(quoteSeedIdent(keyColumn))).SQL()
}

// toPGValue converts a Go value decoded from JSON into the correct pgx wire type for
// a given column, handling NOT-NULL arrays, booleans, numerics, JSONB, and TEXT coercions.
func toPGValue(v any, col string) any {
	// TEXT[] columns with NOT NULL: use empty slice when nil
	if (col == "tags" || col == "default_tags" || col == "incompatible_roles" || col == "role_types" ||
		col == "images" || col == "meta_keywords" || col == "barcodes" || col == "attachments" ||
		col == "skills" || col == "certifications" || col == "watchers" ||
		col == "watcher_names" || col == "dependencies" || col == "serial_numbers") && v == nil {
		return []string{}
	}
	// Boolean columns with NOT NULL: use schema-aligned defaults when nil
	if v == nil {
		if _, ok := notNullBoolDefaultFalse[col]; ok {
			return false
		}
		if _, ok := notNullBoolDefaultTrue[col]; ok {
			return true
		}
	}
	// Numeric columns with NOT NULL: use 0 when nil
	if v == nil {
		switch col {
		case "total_orders", "total_purchases", "total_points_earned", "total_points_redeemed",
			"loyalty_points", "account_balance", "quantity", "display_order", "helpful_count", "not_helpful_count",
			// P0 stub expansions (000171 / 000194): union-key upsert must not write NULL on sparse rows
			"amount", "subtotal", "tax", "refund_total", "annual_amount", "salvage_value",
			"total_amount", "predicted_value",
			"records_total", "records_success", "records_failed":
			return float64(0)
		case "version":
			return float64(1)
		}
	}
	// JSONB and string columns with NOT NULL default: use empty/default when nil
	if v == nil {
		switch col {
		case "included_modules",
			"additional_packages",
			"applied_promotions",
			"applied_discounts",
			"items":
			return []byte("[]")
		case "module_access",
			"page_access",
			"permissions",
			"restrictions",
			"field_permissions",
			"metadata",
			"settings",
			"setting_value",
			"attributes",
			"raw_payload",
			"packaging",
			"conditions",
			"ai_segment",
			"approval_history",
			"schedule_config":
			return []byte("{}")
		case "template_type":
			return "handlebars"
		case "output_format":
			return "html"
		case "currency":
			return "USD"
		case "return_type":
			return "refund"
		case "billing_cycle":
			return "monthly"
		case "method":
			return "straight_line"
		case "payment_method":
			return "cash"
		}
		return nil
	}
	// JSONB columns that may have scalar values (string, number): marshal to JSON
	if col == "setting_value" || col == "content" {
		b, err := json.Marshal(v)
		if err != nil {
			return []byte("{}")
		}
		return b
	}
	switch x := v.(type) {
	case []any:
		// TEXT[] columns: pgx needs []string
		if col == "tags" || col == "default_tags" || col == "incompatible_roles" || col == "role_types" ||
			col == "images" || col == "meta_keywords" || col == "barcodes" || col == "attachments" ||
			col == "skills" || col == "certifications" || col == "watchers" ||
			col == "watcher_names" || col == "dependencies" || col == "serial_numbers" {
			if len(x) == 0 {
				return []string{}
			}
			return sliceAnyToStrings(x)
		}
		// JSONB array/object columns: marshal to JSON
		b, err := json.Marshal(x)
		if err != nil {
			return nil
		}
		return b
	case map[string]any:
		b, err := json.Marshal(x)
		if err != nil {
			return nil
		}
		return b
	default:
		// Numbers in TEXT columns (phone, codes, paper_size, etc.): coerce to string
		if col != "" {
			switch col {
			case "phone", "mobile", "fax", "whatsapp", "other_mobile", "postal_code", "zip_code",
				"supplier_code", "supplier_name", "visit_day", "credit_limit", "current_balance",
				"customer_number", "employee_number", "order_number", "invoice_number", "reference_number",
				"paper_size", "font_size", "model_number", "external_id", "badge_id", "pin", "account_code",
				"customer_name", "reason", "notes", "version_number":
				if n, ok := toInt64(v); ok {
					return fmt.Sprintf("%d", n)
				}
				if f, ok := toFloat64(v); ok {
					return fmt.Sprintf("%v", f)
				}
			case "scale_number":
				// scale_number is NUMERIC(14,4) in product_variants; use nil when overflow (barcode-like values)
				if clampNumeric14_4(v) == nil {
					return nil
				}
			}
		}
		return v
	}
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	}
	return 0, false
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// maxNumeric14_4 is the max value for NUMERIC(14,4): 10 digits before decimal.
const maxNumeric14_4 = 9999999999.9999

func clampNumeric14_4(v any) any {
	f, ok := toFloat64(v)
	if !ok {
		return v
	}
	if f > maxNumeric14_4 || f < -maxNumeric14_4 {
		return nil // let DB use default
	}
	return v
}

func sliceAnyToStrings(a []any) []string {
	out := make([]string, len(a))
	for i, v := range a {
		switch x := v.(type) {
		case string:
			out[i] = x
		case float64, int, int64:
			out[i] = fmt.Sprintf("%v", x)
		}
	}
	return out
}

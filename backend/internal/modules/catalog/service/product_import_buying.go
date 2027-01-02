package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemcode"
)

// loadSupplierIndex reads the company's suppliers when a row names one: their
// ids by id, name and code (names and codes in lower case, a code first).
func (s *DefaultService) loadSupplierIndex(ctx context.Context, tenantID, companyID string, items []types.ProductImportItem) (map[string]string, error) {
	index := map[string]string{}
	named := false
	for _, item := range items {
		named = named || supplierRef(item) != ""
	}
	if !named {
		return index, nil
	}
	codes := map[string]string{}
	const pageSize int32 = 500
	for offset := int32(0); ; offset += pageSize {
		rows, err := s.repo.ListData(ctx, "Vendor", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "__fields": []string{"id", "name", "vendor_code"},
		}, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := strings.TrimSpace(conv.AsString(row["id"]))
			index[id] = id
			if code := strings.ToLower(strings.TrimSpace(conv.AsString(row["vendor_code"]))); code != "" {
				codes[code] = id
			}
			if name := strings.ToLower(strings.TrimSpace(conv.AsString(row["name"]))); name != "" {
				index[name] = id
			}
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	maps.Copy(index, codes)
	return index, nil
}

func supplierRef(item types.ProductImportItem) string {
	if id := strings.TrimSpace(item.SupplierID); id != "" {
		return id
	}
	return strings.TrimSpace(item.SupplierName)
}

// checkImportBuying checks a row's reordering and tracking columns, and turns
// its supplier into an id.
func checkImportBuying(item *types.ProductImportItem, suppliers map[string]string, stored map[string]any) string {
	for _, n := range []struct {
		name  string
		value *float64
	}{
		{"lead_time_days", item.LeadTimeDays}, {"reorder_quantity", item.ReorderQuantity}, {"max_stock_level", item.MaxStockLevel},
	} {
		if n.value != nil && (math.IsNaN(*n.value) || math.IsInf(*n.value, 0) || *n.value < 0) {
			return n.name + " must be a non-negative number"
		}
	}
	if item.LeadTimeDays != nil && (*item.LeadTimeDays != math.Trunc(*item.LeadTimeDays) || *item.LeadTimeDays > math.MaxInt32) {
		return "lead_time_days must be a whole number of days"
	}
	row := map[string]any{}
	if pt := strings.TrimSpace(item.ProductType); pt != "" {
		row["product_type"] = pt
	}
	if item.TrackSerialNumbers != nil {
		row["track_serial_numbers"] = *item.TrackSerialNumbers
	} else if stored == nil {
		row["track_serial_numbers"] = false
	}
	if item.TrackBatches != nil {
		row["track_batches"] = *item.TrackBatches
	} else if stored == nil {
		row["track_batches"] = false
	}
	if item.TrackInventory != nil {
		row["track_inventory"] = *item.TrackInventory
	}
	if err := keepBundleUnstocked(stored, row); err != nil {
		return apperr.ClientMessage(err)
	}
	if err := guardProductTracking(stored, row); err != nil {
		return apperr.ClientMessage(err)
	}
	if tracked(row) && importsStock(*item) {
		return "goods tracked by serial number or batch take no opening stock here; receive them, so their serial numbers or batches are recorded"
	}
	code := map[string]any{}
	addImportItemCode(code, *item)
	if err := itemcode.Tidy(code, nil); err != nil {
		return apperr.ClientMessage(err)
	}
	if ref := supplierRef(*item); ref != "" {
		id := cmp.Or(suppliers[ref], suppliers[strings.ToLower(ref)])
		if id == "" {
			return fmt.Sprintf("supplier %q was not found", ref)
		}
		item.SupplierID = id
	}
	return ""
}

func importsStock(item types.ProductImportItem) bool {
	total := 0.0
	for _, qty := range item.StockByLocation {
		total += qty
	}
	return total > 0 || item.InitialStock != nil && *item.InitialStock > 0
}

func addImportBuying(payload map[string]any, item types.ProductImportItem) {
	if item.SupplierID != "" {
		payload["supplier_id"] = item.SupplierID
	}
	if item.LeadTimeDays != nil {
		payload["lead_time_days"] = int(*item.LeadTimeDays)
	}
	for field, value := range map[string]*float64{"reorder_quantity": item.ReorderQuantity, "max_stock_level": item.MaxStockLevel} {
		if value != nil {
			payload[field] = *value
		}
	}
	for field, value := range map[string]*bool{
		"track_serial_numbers": item.TrackSerialNumbers, "track_batches": item.TrackBatches, "allow_negative_stock": item.AllowNegativeStock,
	} {
		if value != nil {
			payload[field] = *value
		}
	}
}

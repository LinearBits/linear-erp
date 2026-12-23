package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxSupplierPriceItems = 500

// SupplierPriceItem is one item to price.
type SupplierPriceItem struct {
	SupplierID       string `json:"supplier_id"`
	ProductID        string `json:"product_id"`
	ProductVariantID string `json:"product_variant_id,omitempty"`
	// Quantity is in the product's own unit; UnitOfMeasure is the pack it is
	// ordered in, empty when it is ordered by the unit.
	Quantity      float64 `json:"quantity"`
	UnitOfMeasure string  `json:"unit_of_measure,omitempty"`
}

// GetSupplierPricesRequest asks what suppliers charge for items: in currency
// (the company's when empty), on date (today when empty).
type GetSupplierPricesRequest struct {
	Items    []SupplierPriceItem `json:"items"`
	Currency string              `json:"currency,omitempty"`
	Date     string              `json:"date,omitempty"`
}

// GetSupplierPricesResult has one entry for each item asked about, in order:
// null where the supplier's list has no price for it, and everywhere for a
// caller whose role does not show what products cost.
type GetSupplierPricesResult struct {
	Prices []*plugincaps.SupplierPrice `json:"prices"`
}

// GetSupplierPrices prices the lines of an order being drafted.
func (s *Service) GetSupplierPrices(ctx context.Context, req GetSupplierPricesRequest) (*GetSupplierPricesResult, error) {
	if len(req.Items) > maxSupplierPriceItems {
		return nil, apperr.Validation("ask for at most 500 prices at a time")
	}
	if !plugincaps.SeesProductCost(ctx, pluginkit.AuthorizationFromRegistry(s.deps.Registry)) {
		return &GetSupplierPricesResult{Prices: make([]*plugincaps.SupplierPrice, len(req.Items))}, nil
	}
	companyID := tenant.FromContext(ctx).CompanyID
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		var err error
		if currency, err = plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID); err != nil {
			return nil, err
		}
	}
	day := strings.TrimSpace(req.Date)
	if day == "" {
		day = companyday.TodayString(ctx, s.deps.CRUD, companyID, s.deps.Now(ctx))
	} else if _, err := time.Parse(time.DateOnly, day); err != nil {
		return nil, apperr.Validation("date must be a day, YYYY-MM-DD")
	}
	queries := make([]plugincaps.SupplierPriceQuery, len(req.Items))
	for i, item := range req.Items {
		queries[i] = plugincaps.SupplierPriceQuery{
			VendorID: item.SupplierID, ProductID: item.ProductID, VariantID: item.ProductVariantID,
			Quantity: item.Quantity, Unit: strings.TrimSpace(item.UnitOfMeasure), Currency: currency, Day: day,
		}
	}
	prices, err := s.SupplierPrices(ctx, queries)
	if err != nil {
		return nil, err
	}
	return &GetSupplierPricesResult{Prices: prices}, nil
}

// SupplierPrices implements plugincaps.VendorLookupPort.
func (s *Service) SupplierPrices(ctx context.Context, queries []plugincaps.SupplierPriceQuery) ([]*plugincaps.SupplierPrice, error) {
	out := make([]*plugincaps.SupplierPrice, len(queries))
	vendors, products := map[string]bool{}, map[string]bool{}
	var vendorIDs, productIDs []string
	for _, q := range queries {
		if q.VendorID == "" || q.ProductID == "" {
			continue
		}
		if !vendors[q.VendorID] {
			vendors[q.VendorID] = true
			vendorIDs = append(vendorIDs, q.VendorID)
		}
		if !products[q.ProductID] {
			products[q.ProductID] = true
			productIDs = append(productIDs, q.ProductID)
		}
	}
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := s.priceRows(ctx, vendorIDs, productIDs)
	if err != nil {
		return nil, err
	}
	type item struct{ vendor, product string }
	byItem := map[item][]map[string]any{}
	for _, row := range rows {
		key := item{conv.AsString(row["vendor_id"]), conv.AsString(row["product_id"])}
		byItem[key] = append(byItem[key], row)
	}
	for i, q := range queries {
		out[i] = bestPrice(byItem[item{q.VendorID, q.ProductID}], q)
	}
	return out, nil
}

// bestPrice picks the price of q's variant over one for the whole product,
// then one for the unit it is ordered in, then the highest quantity reached,
// then the latest start.
func bestPrice(rows []map[string]any, q plugincaps.SupplierPriceQuery) *plugincaps.SupplierPrice {
	var best map[string]any
	for _, row := range rows {
		variant := conv.AsString(row["product_variant_id"])
		from, to := dayText(row["valid_from"]), dayText(row["valid_to"])
		if (variant != "" && variant != q.VariantID) ||
			!strings.EqualFold(conv.AsString(row["currency"]), q.Currency) ||
			startsAt(row) > q.Quantity ||
			from > q.Day || (to != "" && to < q.Day) {
			continue
		}
		if best == nil || beats(row, best, q.Unit) {
			best = row
		}
	}
	if best == nil {
		return nil
	}
	price := &plugincaps.SupplierPrice{
		ID:           conv.AsString(best["id"]),
		SupplierSKU:  conv.AsString(best["supplier_sku"]),
		UnitPrice:    conv.ToFloat64(best["unit_price"]),
		Currency:     conv.AsString(best["currency"]),
		MinQuantity:  conv.ToFloat64(best["min_quantity"]),
		LeadTimeDays: int(conv.ToFloat64(best["lead_time_days"])),
		ValidTo:      dayText(best["valid_to"]),
	}
	if size := conv.ToFloat64(best[packs.FieldSize]); size > 0 {
		price.Unit, price.UnitsPerPack, price.PackPrice = conv.AsString(best[packs.FieldUnit]), size, price.UnitPrice
		price.UnitPrice = money.Round(price.PackPrice/size, money.MaxDecimals)
	}
	return price
}

// startsAt is the quantity a price starts at in the product's own unit; a
// price per pack needs at least one whole pack.
func startsAt(row map[string]any) float64 {
	from := conv.ToFloat64(row["min_quantity"])
	size := conv.ToFloat64(row[packs.FieldSize])
	if size <= 0 {
		return from
	}
	return packs.Packs{Size: size, Quantity: max(from, 1)}.Units()
}

func beats(row, best map[string]any, unit string) bool {
	if own := conv.AsString(row["product_variant_id"]) != ""; own != (conv.AsString(best["product_variant_id"]) != "") {
		return own
	}
	if same := strings.EqualFold(conv.AsString(row[packs.FieldUnit]), unit); same != strings.EqualFold(conv.AsString(best[packs.FieldUnit]), unit) {
		return same
	}
	if from, reached := startsAt(row), startsAt(best); from != reached {
		return from > reached
	}
	return dayText(row["valid_from"]) > dayText(best["valid_from"])
}

// dayText is a stored date as YYYY-MM-DD, empty when there is none.
func dayText(value any) string {
	day := conv.ToTime(value)
	if day.IsZero() {
		return ""
	}
	return day.Format(time.DateOnly)
}

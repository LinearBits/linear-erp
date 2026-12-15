package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func customerPricingFields(raw any) (groupID, priceListID string) {
	if raw == nil {
		return "", ""
	}
	m := parseJSONObj(raw)
	if m == nil {
		return "", ""
	}
	groupID = strings.TrimSpace(crud.Stringify(m["customer_group_id"]))
	priceListID = strings.TrimSpace(crud.Stringify(m["price_list_id"]))
	payload := parseJSONObj(m["raw_payload"])
	if payload != nil {
		if groupID == "" {
			groupID = strings.TrimSpace(crud.Stringify(payload["customer_group_id"]))
		}
		if priceListID == "" {
			priceListID = strings.TrimSpace(crud.Stringify(payload["price_list_id"]))
		}
	}
	return groupID, priceListID
}

func mapSliceFromAny(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, item := range t {
			if m := parseJSONObj(item); m != nil {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

// priceListLineItems returns line items embedded on a price list row (raw_payload.items).
func priceListLineItems(raw map[string]any) []map[string]any {
	if raw == nil {
		return nil
	}
	if items := mapSliceFromAny(raw["items"]); len(items) > 0 {
		return items
	}
	payload := parseJSONObj(raw["raw_payload"])
	if payload == nil {
		return nil
	}
	return mapSliceFromAny(payload["items"])
}

// priceListLineFor is a list's row for the product: the row for variantID
// when the list has one, else the product's own row (no variant).
func priceListLineFor(raw map[string]any, productID, variantID string) map[string]any {
	pid, vid := strings.TrimSpace(productID), strings.TrimSpace(variantID)
	if pid == "" || raw == nil {
		return nil
	}
	var productLine map[string]any
	for _, line := range priceListLineItems(raw) {
		if strings.TrimSpace(crud.Stringify(line["product_id"])) != pid {
			continue
		}
		v := strings.TrimSpace(crud.Stringify(line["variant_id"]))
		if vid != "" && v == vid {
			return line
		}
		if v == "" && productLine == nil {
			productLine = line
		}
	}
	return productLine
}

// priceListLinePrice is the row's list price at quantity: none below the
// row's minimum quantity (quantity 0 reads as any).
func priceListLinePrice(line map[string]any, quantity float64) (float64, bool) {
	price := conv.ToFloat64(line["price"])
	if price <= 0 {
		return 0, false
	}
	if mq := conv.ToFloat64(line["min_quantity"]); mq > 0 && quantity > 0 && quantity < mq {
		return 0, false
	}
	return price, true
}

func priceListItemsForProduct(
	rawByID map[string]map[string]any,
	productID, variantID string,
	quantity float64,
) map[string]types.PriceListItem {
	out := make(map[string]types.PriceListItem)
	pid := strings.TrimSpace(productID)
	if pid == "" {
		return out
	}
	for listID, raw := range rawByID {
		line := priceListLineFor(raw, pid, variantID)
		if line == nil {
			continue
		}
		price, ok := priceListLinePrice(line, quantity)
		if !ok {
			continue
		}
		out[listID] = types.PriceListItem{
			PriceListID: listID,
			ProductID:   pid,
			Price:       decimal.NewFromFloat(price),
		}
	}
	return out
}

func quantityBreaksForPriceList(raw map[string]any, productID, variantID string) []types.QuantityBreak {
	line := priceListLineFor(raw, productID, variantID)
	if line == nil {
		return nil
	}
	var breaks []types.QuantityBreak
	appendQuantityBreaksFromLine(&breaks, strings.TrimSpace(productID), line)
	return breaks
}

func bestQuantityBreakPrice(breaks []types.QuantityBreak, quantity float64) (float64, bool) {
	if len(breaks) == 0 {
		return 0, false
	}
	sort.Slice(breaks, func(i, j int) bool {
		return breaks[i].MinQuantity > breaks[j].MinQuantity
	})
	for _, qb := range breaks {
		if quantity >= qb.MinQuantity && qb.Price.GreaterThan(decimal.Zero) {
			return qb.Price.InexactFloat64(), true
		}
	}
	return 0, false
}

func appendQuantityBreaksFromLine(breaks *[]types.QuantityBreak, productID string, line map[string]any) {
	if mq := conv.ToFloat64(line["min_quantity"]); mq > 0 {
		if price := conv.ToFloat64(line["price"]); price > 0 {
			*breaks = append(*breaks, types.QuantityBreak{
				ProductID:   productID,
				MinQuantity: mq,
				Price:       decimal.NewFromFloat(price),
			})
		}
	}
	for _, tier := range mapSliceFromAny(line["tiers"]) {
		mq := conv.ToFloat64(tier["min_quantity"])
		price := conv.ToFloat64(tier["price"])
		if mq <= 0 || price <= 0 {
			continue
		}
		*breaks = append(*breaks, types.QuantityBreak{
			ProductID:   productID,
			MinQuantity: mq,
			Price:       decimal.NewFromFloat(price),
		})
	}
}

func stringSliceFromAny(v any) []string {
	switch t := v.(type) {
	case []string:
		out := make([]string, 0, len(t))
		for _, s := range t {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s := strings.TrimSpace(crud.Stringify(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func priceListGroupIDs(pl types.PriceList, raw map[string]any) []string {
	if len(pl.CustomerGroupIDs) > 0 {
		return pl.CustomerGroupIDs
	}
	if raw == nil {
		if pl.CustomerGroupID != "" {
			return []string{pl.CustomerGroupID}
		}
		return nil
	}
	ids := stringSliceFromAny(raw["customer_group_ids"])
	if len(ids) == 0 {
		ids = stringSliceFromAny(raw["customer_groups"])
	}
	payload := parseJSONObj(raw["raw_payload"])
	if len(ids) == 0 && payload != nil {
		ids = stringSliceFromAny(payload["customer_group_ids"])
		if len(ids) == 0 {
			ids = stringSliceFromAny(payload["customer_groups"])
		}
	}
	if len(ids) == 0 && pl.CustomerGroupID != "" {
		ids = []string{pl.CustomerGroupID}
	}
	if len(ids) == 0 {
		ids = stringSliceFromAny(raw["customer_group_id"])
	}
	return ids
}

func priceListPriority(pl types.PriceList, raw map[string]any) int {
	if pl.Priority > 0 {
		return pl.Priority
	}
	if raw == nil {
		return 100
	}
	if p := intFromAny(raw["priority"]); p > 0 {
		return p
	}
	payload := parseJSONObj(raw["raw_payload"])
	if payload != nil {
		if p := intFromAny(payload["priority"]); p > 0 {
			return p
		}
	}
	return 100
}

func intFromAny(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int32:
		return int(t)
	case int64:
		return int(t)
	case float64:
		return int(t)
	case float32:
		return int(t)
	default:
		s := strings.TrimSpace(crud.Stringify(v))
		if s == "" {
			return 0
		}
		var n int
		if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n > 0 {
			return n
		}
		return 0
	}
}

func priceListAppliesToCustomer(groupIDs []string, customerGroupID string) bool {
	if len(groupIDs) == 0 {
		return true
	}
	if customerGroupID == "" {
		return false
	}
	for _, id := range groupIDs {
		if id == customerGroupID {
			return true
		}
	}
	return false
}

func priceListRegion(raw map[string]any) string {
	if raw == nil {
		return ""
	}
	region := strings.TrimSpace(crud.Stringify(raw["region"]))
	if region != "" {
		return region
	}
	payload := parseJSONObj(raw["raw_payload"])
	if payload != nil {
		return strings.TrimSpace(crud.Stringify(payload["region"]))
	}
	return ""
}

func priceListChannels(raw map[string]any) []string {
	if raw == nil {
		return nil
	}
	channels := stringSliceFromAny(raw["channels"])
	if len(channels) > 0 {
		return channels
	}
	payload := parseJSONObj(raw["raw_payload"])
	if payload != nil {
		return stringSliceFromAny(payload["channels"])
	}
	return nil
}

func priceListAppliesToContext(pl types.PriceList, raw map[string]any, listCtx priceListResolveContext) bool {
	if !priceListAppliesToCustomer(priceListGroupIDs(pl, raw), listCtx.CustomerGroupID) {
		return false
	}
	listRegion := priceListRegion(raw)
	if listRegion != "" && listRegion != strings.TrimSpace(listCtx.Region) {
		return false
	}
	channels := priceListChannels(raw)
	if len(channels) > 0 {
		channel := strings.TrimSpace(listCtx.Channel)
		matched := false
		for _, c := range channels {
			if c == channel {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// priceListSellable is a list pricing may use: its window is open, it was not
// turned off, and it is approved. A missing flag keeps the stored default
// (active and approved) so older rows still price.
func priceListSellable(raw map[string]any, pl types.PriceList, now time.Time) bool {
	if !priceListEffective(pl, now) {
		return false
	}
	if raw == nil {
		return true
	}
	if active, ok := raw["is_active"]; ok && !conv.ToBool(active) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(conv.AsString(raw["approval_status"]))) {
	case "", "approved":
		return true
	default:
		return false
	}
}

// priceListEffective reports whether now is inside the list's window. The
// bounds are dates the company picks: whole days in its timezone, which now
// carries (PricingEngine.companyNow), so "valid to" includes its day.
func priceListEffective(pl types.PriceList, now time.Time) bool {
	return validitywindow.Contains(pl.EffectiveFrom, pl.EffectiveTo, now, now.Location())
}

// parseJSONObj reads a JSON object stored as text or already decoded.
func parseJSONObj(raw any) map[string]any {
	m, _ := conv.JSONObject(raw)
	return m
}

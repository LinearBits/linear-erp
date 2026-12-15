package service

import (
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

type priceListResolveContext struct {
	CustomerGroupID     string
	CustomerPriceListID string
	ActivePriceListID   *string
	DefaultPriceListID  string
	Region              string
	Channel             string
	// B-P5: FilterMode controls which price lists are considered for this context.
	// "all" (default) — use all active price lists.
	// "assigned" — restrict to AllowedPriceListIDs only.
	FilterMode          string
	AllowedPriceListIDs []string
	// VariantID picks a list's row for that variant over the product's own
	// row; Quantity (0: any) is checked against a row's minimum quantity.
	VariantID string
	Quantity  float64
}

type priceListCandidate struct {
	id       string
	name     string
	priority int
}

func buildPriceListCandidates(
	active map[string]types.PriceList,
	rawByID map[string]map[string]any,
	listCtx priceListResolveContext,
	now time.Time,
) []priceListCandidate {
	// B-P5: Build an allowlist when FilterMode == "assigned". It binds an
	// explicitly chosen list as much as the automatic candidates.
	var allowSet map[string]bool
	if listCtx.FilterMode == "assigned" {
		allowSet = make(map[string]bool, len(listCtx.AllowedPriceListIDs))
		for _, id := range listCtx.AllowedPriceListIDs {
			allowSet[id] = true
		}
	}

	if listCtx.ActivePriceListID != nil {
		id := *listCtx.ActivePriceListID
		if id == "" || (allowSet != nil && !allowSet[id]) {
			return nil
		}
		pl, ok := active[id]
		if !ok || !priceListEffective(pl, now) {
			return nil
		}
		raw := rawByID[pl.ID]
		if !priceListAppliesToContext(pl, raw, listCtx) {
			return nil
		}
		return []priceListCandidate{{
			id:       pl.ID,
			name:     pl.Name,
			priority: priceListPriority(pl, raw),
		}}
	}

	seen := make(map[string]struct{})
	var ordered []priceListCandidate

	add := func(id string) {
		if id == "" {
			return
		}
		// Enforce allowlist when filter mode is "assigned".
		if allowSet != nil && !allowSet[id] {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		pl, ok := active[id]
		if !ok || !priceListEffective(pl, now) {
			return
		}
		raw := rawByID[id]
		if !priceListAppliesToContext(pl, raw, listCtx) {
			return
		}
		seen[id] = struct{}{}
		ordered = append(ordered, priceListCandidate{
			id:       pl.ID,
			name:     pl.Name,
			priority: priceListPriority(pl, raw),
		})
	}

	add(listCtx.CustomerPriceListID)
	for _, pl := range active {
		add(pl.ID)
	}
	add(listCtx.DefaultPriceListID)

	if len(ordered) == 0 {
		return nil
	}

	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].priority != ordered[j].priority {
			return ordered[i].priority < ordered[j].priority
		}
		return ordered[i].id < ordered[j].id
	})

	// Customer-assigned list stays first when present (matches TS prepending customer list).
	if listCtx.CustomerPriceListID != "" {
		for i, c := range ordered {
			if c.id == listCtx.CustomerPriceListID {
				if i > 0 {
					customer := ordered[i]
					copy(ordered[1:i+1], ordered[0:i])
					ordered[0] = customer
				}
				break
			}
		}
	}

	return ordered
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(crud.Stringify(m[key]))
}

func priceListResolveContextFromMap(m map[string]any) priceListResolveContext {
	if m == nil {
		return priceListResolveContext{}
	}
	listCtx := priceListResolveContext{
		CustomerGroupID:     stringFromMap(m, "customer_group_id"),
		CustomerPriceListID: stringFromMap(m, "price_list_id"),
		DefaultPriceListID:  stringFromMap(m, "default_price_list_id"),
		Region:              stringFromMap(m, "region"),
		Channel:             stringFromMap(m, "channel"),
	}
	if raw, ok := m["active_price_list_id"]; ok {
		if s, ok := raw.(string); ok {
			listCtx.ActivePriceListID = &s
		} else if s := strings.TrimSpace(crud.Stringify(raw)); s != "" || raw == "" {
			v := s
			listCtx.ActivePriceListID = &v
		}
	}
	// B-P5: Populate filter mode and allowed list IDs from the register config.
	if mode := strings.TrimSpace(stringFromMap(m, "price_list_filter_mode")); mode != "" {
		listCtx.FilterMode = strings.ToLower(mode)
	}
	listCtx.AllowedPriceListIDs = stringSliceFromAny(m["allowed_price_list_ids"])
	return listCtx
}

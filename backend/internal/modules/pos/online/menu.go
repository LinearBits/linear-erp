package online

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Limits on what a menu reads: a restaurant's menu is far below them.
const (
	maxMenuItems    = 500
	maxMenuVariants = 2000
	maxCategories   = 1000
	maxGroups       = 500
	maxOptions      = 5000
)

// Option is one choice of a modifier group.
type Option struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

// Group is a modifier group as the till asks it: at least Min choices, at most
// Max (0 for any number).
type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Min     int      `json:"min"`
	Max     int      `json:"max"`
	Options []Option `json:"options"`

	productIDs, categoryIDs []string
}

func (g Group) appliesTo(productID, categoryID string) bool {
	if len(g.productIDs) == 0 && len(g.categoryIDs) == 0 {
		return true
	}
	return slices.Contains(g.productIDs, productID) || (categoryID != "" && slices.Contains(g.categoryIDs, categoryID))
}

// Variant is one of the sizes or kinds a product is sold in.
type Variant struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

// Item is one product on the menu. A product with Variants is ordered by one of
// them, and Price is then the lowest.
type Item struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CategoryID  string    `json:"category_id"`
	Price       float64   `json:"price"`
	SoldOut     bool      `json:"sold_out,omitempty"`
	Variants    []Variant `json:"variants,omitempty"`
	GroupIDs    []string  `json:"group_ids,omitempty"`
}

// Category is a heading of the menu.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type menu struct {
	// tooLong: the page's categories hold more than a page shows; the rest is
	// left out.
	tooLong    bool
	categories []Category
	items      []Item
	groups     []Group
}

func (m *menu) item(id string) *Item {
	for i := range m.items {
		if m.items[i].ID == id {
			return &m.items[i]
		}
	}
	return nil
}

// notOrderable says why a product, or one of its variants, cannot be ordered by
// somebody who is not at the till, or "" when it can.
func notOrderable(row map[string]any) string {
	is := func(key string, want bool) bool { v, ok := row[key].(bool); return ok && v == want }
	productType := strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(conv.AsString(row["product_type"]))))
	switch {
	case is("is_active", false) || is("archived", true) || is("is_sellable", false) || is("available_in_pos", false):
		return "is not for sale at the till"
	case productType == "gift_card" || productType == "giftcard" || productType == "gift_certificate":
		return "is a gift card"
	case is("requires_age_verification", true):
		return "needs an age check"
	case is("track_serial_numbers", true) || is("track_batches", true):
		return "is tracked by serial number or batch"
	case templateengine.ReceiptUnit(conv.AsString(row["unit_of_measure"]), "en") != "":
		return "is sold by weight or measure"
	}
	return ""
}

// loadMenu is what the page offers: the products of its categories and the ones
// it names, without those that cannot be ordered online or have no price. only
// narrows it to some products, for an order.
func (s *Service) loadMenu(ctx context.Context, page *Page, only []string) (*menu, error) {
	rows, err := s.menuProducts(ctx, page, only)
	if err != nil {
		return nil, err
	}
	tooLong := len(rows) > maxMenuItems
	rows = rows[:min(len(rows), maxMenuItems)]
	names, err := s.categoryNames(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, conv.AsString(row["id"]))
	}
	variants, err := s.variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	m := &menu{tooLong: tooLong, categories: []Category{}, items: []Item{}, groups: []Group{}}
	for _, row := range rows {
		id, category := conv.AsString(row["id"]), conv.AsString(row["category_id"])
		if names[category] == "" {
			category = ""
		}
		item := Item{
			ID: id, Name: conv.AsString(row["name"]), CategoryID: category, SoldOut: slices.Contains(page.SoldOutIDs, id),
			Description: strings.TrimSpace(cmp.Or(conv.AsString(row["short_description"]), conv.AsString(row["description"]))),
		}
		hasVariants := len(variants[id]) > 0
		for _, v := range variants[id] {
			if notOrderable(v) == "" {
				item.Variants = append(item.Variants, Variant{ID: conv.AsString(v["id"]), Name: conv.AsString(v["name"])})
			}
		}
		if hasVariants && len(item.Variants) == 0 {
			continue
		}
		m.items = append(m.items, item)
	}
	if err := s.priceMenu(ctx, m); err != nil {
		return nil, err
	}
	m.groups, err = s.modifierGroups(ctx, m.items)
	if err != nil {
		return nil, err
	}
	for i := range m.items {
		item := &m.items[i]
		for _, g := range m.groups {
			if g.appliesTo(item.ID, item.CategoryID) {
				item.GroupIDs = append(item.GroupIDs, g.ID)
			}
		}
	}
	m.sort(page.CategoryIDs, names)
	return m, nil
}

// priceMenu puts the till's list price on everything and takes off what has none.
func (s *Service) priceMenu(ctx context.Context, m *menu) error {
	if len(m.items) == 0 {
		return nil
	}
	ask := []plugincaps.OrderQuoteLine{}
	for _, item := range m.items {
		if len(item.Variants) == 0 {
			ask = append(ask, plugincaps.OrderQuoteLine{ProductID: item.ID})
		}
		for _, v := range item.Variants {
			ask = append(ask, plugincaps.OrderQuoteLine{ProductID: item.ID, VariantID: v.ID})
		}
	}
	quotes, err := s.quotes.Resolve(ctx)
	if err != nil {
		return err
	}
	prices, err := quotes.ListPrices(ctx, ask)
	if err != nil {
		return err
	}
	at := 0
	for i := range m.items {
		item := &m.items[i]
		if len(item.Variants) == 0 {
			item.Price = prices[at]
			at++
			continue
		}
		for j := range item.Variants {
			item.Variants[j].Price = prices[at]
			at++
		}
		item.Variants = slices.DeleteFunc(item.Variants, func(v Variant) bool { return v.Price <= 0 })
		if len(item.Variants) > 0 {
			item.Price = slices.MinFunc(item.Variants, func(a, b Variant) int { return cmp.Compare(a.Price, b.Price) }).Price
		}
	}
	m.items = slices.DeleteFunc(m.items, func(i Item) bool { return i.Price <= 0 })
	return nil
}

// sort orders the menu by the page's categories, then the others by name, and
// lists the categories that have something in them.
func (m *menu) sort(chosen []string, names map[string]string) {
	rank := func(id string) int {
		if i := slices.Index(chosen, id); i >= 0 {
			return i
		}
		if id == "" {
			return len(chosen) + 1
		}
		return len(chosen)
	}
	slices.SortStableFunc(m.items, func(a, b Item) int {
		return cmp.Or(
			cmp.Compare(rank(a.CategoryID), rank(b.CategoryID)),
			cmp.Compare(names[a.CategoryID], names[b.CategoryID]),
			cmp.Compare(a.CategoryID, b.CategoryID),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
		)
	})
	for _, item := range m.items {
		if n := len(m.categories); n == 0 || m.categories[n-1].ID != item.CategoryID {
			m.categories = append(m.categories, Category{ID: item.CategoryID, Name: cmp.Or(names[item.CategoryID], "Other")})
		}
	}
}

// menuProducts are the rows of the products on the page, each once.
func (s *Service) menuProducts(ctx context.Context, page *Page, only []string) ([]map[string]any, error) {
	out, seen := []map[string]any{}, map[string]bool{}
	read := func(filter map[string]any) error {
		rows, _, err := s.catalog.ListProductRecords(pagination.WithScan(ctx), scoped(ctx, filter), maxMenuItems+1, 0)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if id := conv.AsString(row["id"]); !seen[id] && notOrderable(row) == "" && (only == nil || slices.Contains(only, id)) {
				seen[id] = true
				out = append(out, row)
			}
		}
		return nil
	}
	if len(page.CategoryIDs) > 0 {
		filter := map[string]any{"category_id": map[string]any{"$in": page.CategoryIDs}, "is_active": true, "available_in_pos": true}
		if only != nil {
			filter["id"] = map[string]any{"$in": only}
		}
		if err := read(filter); err != nil {
			return nil, err
		}
	}
	named := page.ProductIDs
	if only != nil {
		named = slices.DeleteFunc(slices.Clone(named), func(id string) bool { return !slices.Contains(only, id) })
	}
	if len(named) > 0 {
		if err := read(map[string]any{"id": map[string]any{"$in": named}}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// products are the company's product rows with these ids.
func (s *Service) products(ctx context.Context, ids []string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for batch := range slices.Chunk(ids, maxMenuItems) {
		rows, _, err := s.catalog.ListProductRecords(ctx, scoped(ctx, map[string]any{"id": map[string]any{"$in": batch}}), int32(len(batch)), 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[conv.AsString(row["id"])] = row
		}
	}
	return out, nil
}

// variants are the variants of the products, active or not: a product that has
// any is only sold by one.
func (s *Service) variants(ctx context.Context, productIDs []string) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, _, err := s.catalog.ListVariantRecords(pagination.WithScan(ctx), scoped(ctx, map[string]any{"product_id": map[string]any{"$in": productIDs}}), maxMenuVariants+1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) > maxMenuVariants {
		return nil, apperr.Validation("the menu has too many variants")
	}
	for _, row := range rows {
		id := conv.AsString(row["product_id"])
		out[id] = append(out[id], row)
	}
	return out, nil
}

func (s *Service) categoryNames(ctx context.Context) (map[string]string, error) {
	rows, err := s.catalog.ListCategories(ctx, maxCategories)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		if v, ok := row["is_active"].(bool); !ok || v {
			out[conv.AsString(row["id"])] = strings.TrimSpace(conv.AsString(row["name"]))
		}
	}
	return out, nil
}

// modifierGroups are the till's active groups that have something to choose, as
// ModifierSheet asks them.
func (s *Service) modifierGroups(ctx context.Context, items []Item) ([]Group, error) {
	if len(items) == 0 {
		return []Group{}, nil
	}
	ctx = pagination.WithScan(ctx)
	filter := pagination.IncludeTotal(scoped(ctx, map[string]any{"is_active": true}))
	rows, total, err := s.deps.CRUD.List(ctx, "POSModifierGroup", filter, pagination.ScanPageSize, 0)
	if err != nil {
		return nil, err
	}
	if total > int64(len(rows)) {
		return nil, apperr.Validation("too many active modifier groups to build the menu")
	}
	slices.SortStableFunc(rows, byDisplayOrder)
	groups := []Group{}
	var ids []string
	for _, row := range rows {
		g := Group{
			ID: conv.AsString(row["id"]), Name: conv.AsString(row["name"]), Min: conv.ToInt(row["min_select"]), Max: conv.ToInt(row["max_select"]),
			productIDs: conv.AsStringList(row["product_ids"]), categoryIDs: conv.AsStringList(row["category_ids"]),
		}
		if !slices.ContainsFunc(items, func(i Item) bool { return g.appliesTo(i.ID, i.CategoryID) }) {
			continue
		}
		if conv.ToBool(row["required"]) {
			g.Min = max(g.Min, 1)
		}
		if conv.AsString(row["selection_mode"]) == "single" {
			g.Max = 1
		}
		groups = append(groups, g)
		ids = append(ids, g.ID)
	}
	if len(ids) == 0 {
		return groups, nil
	}
	if len(ids) > maxGroups {
		return nil, apperr.Validation("the menu has too many modifier groups")
	}
	filter = scoped(ctx, map[string]any{"is_active": true, "group_id": map[string]any{"$in": ids}})
	options, _, err := s.deps.CRUD.List(ctx, "POSModifierOption", filter, maxOptions+1, 0)
	if err != nil {
		return nil, err
	}
	if len(options) > maxOptions {
		return nil, apperr.Validation("the menu has too many modifier options")
	}
	slices.SortStableFunc(options, byDisplayOrder)
	byGroup := map[string][]Option{}
	for _, row := range options {
		id := conv.AsString(row["group_id"])
		byGroup[id] = append(byGroup[id], Option{
			ID: conv.AsString(row["id"]), Name: conv.AsString(row["name"]), Price: conv.ToFloat64(row["price_delta"]),
		})
	}
	for i := range groups {
		groups[i].Options = byGroup[groups[i].ID]
	}
	return slices.DeleteFunc(groups, func(g Group) bool { return len(g.Options) == 0 }), nil
}

func byDisplayOrder(a, b map[string]any) int {
	return cmp.Or(
		cmp.Compare(conv.ToInt(a["display_order"]), conv.ToInt(b["display_order"])),
		cmp.Compare(conv.AsString(a["name"]), conv.AsString(b["name"])),
	)
}

func scoped(ctx context.Context, filter map[string]any) map[string]any {
	scope := tenant.FromContext(ctx)
	filter["tenant_id"], filter["company_id"], filter["__skip_total"] = scope.TenantID, scope.CompanyID, true
	return filter
}

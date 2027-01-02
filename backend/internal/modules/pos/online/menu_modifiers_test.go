package online

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type modifierCatalog struct {
	plugincaps.CRUDPort
	groups, options []map[string]any
}

func (c modifierCatalog) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if filters["tenant_id"] != "tenant" || filters["company_id"] != "shop" || filters["is_active"] != true {
		return nil, 0, fmt.Errorf("missing active company scope on %s", entity)
	}
	if !pagination.IsScan(ctx) {
		limit = min(limit, pagination.MaxPageSize)
	}
	rows := c.groups
	if entity == "POSModifierOption" {
		f, _ := filters["group_id"].(map[string]any)
		ids, _ := f["$in"].([]string)
		rows = nil
		for _, row := range c.options {
			if slices.Contains(ids, row["group_id"].(string)) {
				rows = append(rows, row)
			}
		}
	}
	return rows[offset:min(len(rows), int(offset+limit))], int64(len(rows)), nil
}

func TestMenuModifiersIgnoreUnrelatedProductsBeforeApplyingLimits(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant", CompanyID: "shop"})
	var c modifierCatalog
	for i := range maxGroups {
		c.groups = append(c.groups, map[string]any{"id": fmt.Sprint(i), "product_ids": []string{"elsewhere"}})
	}
	c.groups = append(c.groups,
		map[string]any{"id": "size", "product_ids": []string{"burger"}, "required": true, "selection_mode": "single"},
		map[string]any{"id": "extras", "category_ids": []string{"mains"}},
		map[string]any{"id": "all"},
	)
	for i := range maxOptions {
		c.options = append(c.options, map[string]any{"id": fmt.Sprint(i), "group_id": "0"})
	}
	for _, id := range []string{"size", "extras", "all"} {
		c.options = append(c.options, map[string]any{"id": id + "-option", "group_id": id})
	}
	s := &Service{}
	s.deps.CRUD = c
	groups, err := s.modifierGroups(ctx, []Item{{ID: "burger", CategoryID: "mains"}})
	if err != nil || len(groups) != 3 {
		t.Fatalf("menu groups: %v, %v", groups, err)
	}
	for _, g := range groups {
		if len(g.Options) != 1 || g.Options[0].ID != g.ID+"-option" {
			t.Fatalf("wrong menu options for %s", g.ID)
		}
		if g.ID == "size" && (g.Min != 1 || g.Max != 1) {
			t.Fatalf("lost mandatory single choice: %v", g)
		}
	}
}

func TestMenuRejectsPartialModifierLists(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant", CompanyID: "shop"})
	items := []Item{{ID: "burger"}}
	s := &Service{}
	s.deps.CRUD = modifierCatalog{groups: make([]map[string]any, maxGroups+1)}
	if _, err := s.modifierGroups(ctx, items); err == nil {
		t.Fatal("accepted a partial set of modifier groups")
	}
	c := modifierCatalog{groups: []map[string]any{{"id": "all"}}}
	for range maxOptions + 1 {
		c.options = append(c.options, map[string]any{"group_id": "all"})
	}
	s.deps.CRUD = c
	if _, err := s.modifierGroups(ctx, items); err == nil {
		t.Fatal("accepted a partial set of modifier options")
	}
}

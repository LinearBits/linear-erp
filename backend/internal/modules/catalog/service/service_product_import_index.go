package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func resolveWarehouseRef(ref string, byID, byName map[string]string) string {
	if ref == "" {
		return ""
	}
	if id, ok := byID[ref]; ok {
		return id
	}
	if id, ok := byName[strings.ToLower(ref)]; ok {
		return id
	}
	return ""
}

func (s *DefaultService) visitCompanyEntities(
	ctx context.Context,
	entity, tenantID, companyID string,
	visit func(map[string]any),
) error {
	const pageSize int32 = 500
	for offset := int32(0); ; offset += pageSize {
		rows, err := s.repo.ListData(ctx, entity, map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
		}, pageSize, offset)
		if err != nil {
			return err
		}
		for _, r := range rows {
			visit(r)
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	return nil
}

// loadCompanyProductSKUIndex reads the products with a SKU that the caller may
// reach: their ids by SKU, and their names by id.
func (s *DefaultService) loadCompanyProductSKUIndex(ctx context.Context, tenantID, companyID string) (ids, names map[string]string, err error) {
	ids, names = map[string]string{}, map[string]string{}
	err = s.visitCompanyEntities(ctx, "Product", tenantID, companyID, func(r map[string]any) {
		sku := strings.ToLower(strings.TrimSpace(conv.AsString(r["sku"])))
		id := strings.TrimSpace(conv.AsString(r["id"]))
		if sku != "" && id != "" && s.inDataScope(ctx, "Product", r) {
			ids[sku], names[id] = id, conv.AsString(r["name"])
		}
	})
	if err != nil {
		return nil, nil, err
	}
	return ids, names, nil
}

func (s *DefaultService) loadCompanyCategoryIndex(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	out := map[string]string{}
	err := s.visitCompanyEntities(ctx, "Category", tenantID, companyID, func(r map[string]any) {
		name := strings.ToLower(strings.TrimSpace(conv.AsString(r["name"])))
		id := strings.TrimSpace(conv.AsString(r["id"]))
		if name != "" && id != "" {
			out[name] = id
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *DefaultService) loadCompanyWarehouseIndex(ctx context.Context, tenantID, companyID string) (map[string]string, map[string]string, error) {
	byID := map[string]string{}
	byName := map[string]string{}
	rows, err := s.repo.ListData(ctx, "Warehouse", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
	}, 200, 0)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		id := strings.TrimSpace(conv.AsString(r["id"]))
		if id == "" {
			continue
		}
		byID[id] = id
		if name := strings.ToLower(strings.TrimSpace(conv.AsString(r["name"]))); name != "" {
			byName[name] = id
		}
		if code := strings.ToLower(strings.TrimSpace(conv.AsString(r["code"]))); code != "" {
			byName[code] = id
		}
	}
	return byID, byName, nil
}

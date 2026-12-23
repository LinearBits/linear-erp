package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NormalizeItemCreate names a new line after its product (see fillLineProduct).
func (s *Service) NormalizeItemCreate(ctx context.Context, data map[string]any) error {
	if err := NormalizeRmaItemCreate(ctx, data); err != nil {
		return err
	}
	return s.fillLineProduct(ctx, data)
}

// NormalizeRequestCreate names a new request's customer (see
// fillRequestCustomer), dates it today unless it names its day, and numbers it
// when it has no number.
func (s *Service) NormalizeRequestCreate(ctx context.Context, data map[string]any) error {
	if err := s.fillRequestCustomer(ctx, data); err != nil {
		return err
	}
	if data != nil && (data["requested_at"] == nil || data["requested_at"] == "") {
		data["requested_at"] = companyday.TodayString(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID, s.deps.Now(ctx))
	}
	return s.assignRequestNumber(ctx, data)
}

// NormalizeRequestUpdate renames a request whose customer changes; a decided
// request keeps its customer and reason (guardDecidedRequestHeader).
func (s *Service) NormalizeRequestUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := s.guardDecidedRequestHeader(ctx, id, data); err != nil {
		return err
	}
	return s.fillRequestCustomer(ctx, data)
}

// fillLineProduct gives a line that picks a product the product's name and
// SKU, unless the line types its own: the lists, the board and the line's
// title read them, and the form only picks the product.
func (s *Service) fillLineProduct(ctx context.Context, data map[string]any) error {
	productID := strings.TrimSpace(conv.AsString(data["product_id"]))
	if productID == "" {
		return nil
	}
	product, err := s.companyRecord(ctx, "Product", productID, "choose a product of this company")
	if err != nil {
		return err
	}
	for field, from := range map[string]string{"product_name": "name", "sku": "sku"} {
		if strings.TrimSpace(conv.AsString(data[field])) == "" {
			data[field] = strings.TrimSpace(conv.AsString(product[from]))
		}
	}
	return nil
}

// fillRequestCustomer gives a request that picks a customer record that
// customer's name, unless the request types its own.
func (s *Service) fillRequestCustomer(ctx context.Context, data map[string]any) error {
	if data == nil {
		return nil
	}
	customerID := strings.TrimSpace(conv.AsString(data["customer_id"]))
	if customerID == "" || strings.TrimSpace(conv.AsString(data["customer_name"])) != "" {
		return nil
	}
	customer, err := s.companyRecord(ctx, "Customer", customerID, "choose a customer of this company")
	if err != nil {
		return err
	}
	name := strings.TrimSpace(conv.AsString(customer["full_name"]))
	if name == "" {
		name = strings.TrimSpace(conv.AsString(customer["first_name"]) + " " + conv.AsString(customer["last_name"]))
	}
	if name != "" {
		data["customer_name"] = name
	}
	return nil
}

// companyRecord reads a record the open company may reference.
func (s *Service) companyRecord(ctx context.Context, entity, id, refused string) (map[string]any, error) {
	record, err := s.deps.CRUD.Get(ctx, entity, id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, apperr.Validation(refused)
		}
		return nil, err
	}
	if record == nil {
		return nil, apperr.Validation(refused)
	}
	scope := tenant.FromContext(ctx)
	if owner := conv.AsString(record["tenant_id"]); scope.TenantID != "" && owner != "" && owner != scope.TenantID {
		return nil, apperr.Validation(refused)
	}
	if owner := conv.AsString(record["company_id"]); scope.CompanyID != "" && owner != "" && owner != scope.CompanyID {
		return nil, apperr.Validation(refused)
	}
	return record, nil
}

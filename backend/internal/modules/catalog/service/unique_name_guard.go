package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// uniqueField is a text field no two live records of an entity may share in a
// company (compared trimmed and case-insensitively).
type uniqueField struct {
	field   string
	message string
	// same narrows a clash to rows in the same group (a category's parent);
	// nil compares every row of the company.
	same func(row map[string]any) bool
}

var (
	brandUniqueFields = []uniqueField{
		{field: "name", message: "a brand with this name already exists"},
		{field: "code", message: "a brand with this code already exists"},
	}
	// Two products with one name cannot be told apart at the till or on a
	// purchase order.
	productUniqueFields = []uniqueField{
		{field: "name", message: "a product with this name already exists"},
	}
	// Units the platform ships (no company) count too: a shop's own "Kilogram"
	// would sit beside the shared one in every unit picker.
	// Variants name their options by attribute name (Size: XL): two "Size"
	// attributes would overwrite each other in the variant generator.
	attributeUniqueFields = []uniqueField{
		{field: "attribute_name", message: "an attribute with this name already exists"},
		{field: "attribute_code", message: "an attribute with this code already exists"},
	}
	unitUniqueFields = []uniqueField{
		{field: "name", message: "a unit with this name already exists"},
		{field: "code", message: "a unit with this code already exists"},
		{field: "abbreviation", message: "a unit with this abbreviation already exists"},
	}
)

// rejectDuplicateFields refuses a create or update whose value for one of
// fields is already used by another live (not archived) record of entity in
// the company. A field the save leaves out or blank is not checked.
func (s *DefaultService) rejectDuplicateFields(ctx context.Context, entity, id string, data map[string]any, fields []uniqueField) error {
	id = strings.TrimSpace(id)
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	for _, f := range fields {
		value := strings.TrimSpace(conv.AsString(data[f.field]))
		if value == "" {
			continue
		}
		filters := map[string]any{f.field: map[string]any{"$ieq": value}}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, err := s.repo.ListData(ctx, entity, filters, 50, 0)
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "catalog.unique_field.list_failed", "catalog.service.rejectDuplicateFields", "list", err)
		}
		for _, row := range rows {
			if id != "" && conv.AsString(row["id"]) == id {
				continue
			}
			if row["archived"] == true || (f.same != nil && !f.same(row)) {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(conv.AsString(row[f.field])), value) {
				return apperr.Conflict(f.message).WithDetails(map[string]any{"field": f.field})
			}
		}
	}
	return nil
}

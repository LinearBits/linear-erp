package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// importCustomFields reads the company's own product fields.
func (s *DefaultService) importCustomFields(ctx context.Context) (customfields.Fields, error) {
	if s.deps.DB == nil {
		return nil, nil
	}
	fields, err := customfields.Load(ctx, postgres.Querier(ctx, s.deps.DB), "Product")
	if err != nil || s.authz == nil {
		return fields, err
	}
	return fields.AskedOf(func(f customfields.Field) bool {
		return s.requireWritable(ctx, "Product", map[string]any{customfields.Column: map[string]any{f.Key: true}}, plugincaps.ActionCreate) == nil
	}), nil
}

// checkImportCustomFields checks a row's values for the company's own fields,
// so a dry run already names a wrong one and a new product without a required
// one.
func (s *DefaultService) checkImportCustomFields(ctx context.Context, item *types.ProductImportItem, fields customfields.Fields, create bool) string {
	if len(item.CustomFields) == 0 && (!create || len(fields) == 0) {
		return ""
	}
	action, check := plugincaps.ActionEdit, fields.ForUpdate
	if create {
		action, check = plugincaps.ActionCreate, fields.ForCreate
	}
	if len(item.CustomFields) > 0 {
		if err := s.requireWritable(ctx, "Product", map[string]any{customfields.Column: item.CustomFields}, action); err != nil {
			return apperr.ClientMessage(err)
		}
	}
	values, err := check(item.CustomFields)
	if err != nil {
		return apperr.ClientMessage(err)
	}
	item.CustomFields = values
	return ""
}

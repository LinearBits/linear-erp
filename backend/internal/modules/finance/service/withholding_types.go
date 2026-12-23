package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func newWithholdingTypeService(deps pluginkit.ServiceDeps, svc func() *DefaultService) *crud.BaseService[map[string]any] {
	return crud.NewBaseServiceFromDeps[map[string]any](crud.EntityConfig{
		EntityName:     withholdingTypeEntity,
		Module:         "finance",
		EnableRevision: true,
		Validators:     crud.RequireFields("code", "name", "applies_to", "rate"),
		BeforeCreate: func(_ context.Context, data map[string]any) error {
			return checkWithholdingType(data)
		},
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			return checkWithholdingType(data)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc().refuseDeletingUsedWithholdingType(ctx, id)
		},
	}, deps)
}

// WithholdingTypes is the CRUD service for withholding types.
func (s *DefaultService) WithholdingTypes() crud.Service {
	return s.withholdings
}

func checkWithholdingType(data map[string]any) error {
	refuse := func(field, message string) error {
		return apperr.Validation(message).WithDetails(map[string]any{"field": field})
	}
	for _, field := range []string{"code", "name"} {
		if v, ok := data[field]; ok {
			data[field] = strings.Join(strings.Fields(crud.Stringify(v)), " ")
		}
	}
	if v, ok := data["applies_to"]; ok {
		if side := crud.Stringify(v); side != types.WithholdingSupplier && side != types.WithholdingCustomer {
			return refuse("applies_to", "Choose whether it is deducted from suppliers or by customers.")
		}
	}
	if v, ok := data["rate"]; ok {
		rate, valid := conv.AsFloat64(v)
		if !valid || !(rate > 0) || rate >= 100 {
			return refuse("rate", "The rate is a percentage above 0 and below 100.")
		}
		if math.Abs(rate*10_000-math.Round(rate*10_000)) > 1e-6 {
			return refuse("rate", "Use at most 4 digits after the point.")
		}
	}
	if v, ok := data["minimum_amount"]; ok && v != nil {
		if minimum, valid := conv.AsFloat64(v); !valid || minimum < 0 || math.IsInf(minimum, 0) {
			return refuse("minimum_amount", "The smallest amount cannot be below zero.")
		}
	}
	return nil
}

func (s *DefaultService) refuseDeletingUsedWithholdingType(ctx context.Context, id string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	rows, _, err := s.payments.Repo().List(ctx, "Payment", map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "withholding_type_id": id, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return apperr.Conflict("Payments use this withholding type. Switch it off instead.")
	}
	return nil
}

package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// segmentMetricFields are computed audience figures. A segment save cannot set them.
var segmentMetricFields = []string{"customer_count", "avg_ltv", "avg_order_frequency", "refreshed_at", "next_refresh_at", "refresh_problem"}

func newCustomerSegmentService(deps pluginkit.ServiceDeps) *crud.BaseService[types.CustomerSegment] {
	cfg := crud.EntityConfigFor("CustomerSegment", "customers")
	cfg.NormalizeCreate = normalizeCustomerSegmentCreate
	cfg.NormalizeUpdate = normalizeCustomerSegmentUpdate
	return crud.NewBaseServiceFromDeps[types.CustomerSegment](cfg, deps)
}

func normalizeCustomerSegmentCreate(_ context.Context, data map[string]any) error {
	return prepareCustomerSegment(data, false)
}

func normalizeCustomerSegmentUpdate(_ context.Context, _ string, data map[string]any) error {
	return prepareCustomerSegment(data, true)
}

func prepareCustomerSegment(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("customer segment data is required")
	}
	for _, field := range segmentMetricFields {
		delete(data, field)
	}
	for _, field := range []string{"rules", "rules_match"} {
		if data[field] != nil {
			return apperr.Validation("the rules of a segment are set on the segment, which also works out its members").WithDetails(map[string]any{"field": field})
		}
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}, update); err != nil {
		return err
	}
	if err := normalizeSegmentCode(data, update); err != nil {
		return err
	}
	return normalizeSegmentStatus(data, !update)
}

func normalizeSegmentCode(data map[string]any, update bool) error {
	raw, ok := data["code"]
	if !ok {
		if update {
			return nil
		}
		return apperr.Validation("code is required")
	}
	code := strings.ToUpper(strings.TrimSpace(conv.AsString(raw)))
	code = strings.ReplaceAll(code, " ", "_")
	var b strings.Builder
	for _, r := range code {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	code = strings.Trim(b.String(), "_")
	if code == "" {
		return apperr.Validation("code is required")
	}
	data["code"] = code
	return nil
}

func normalizeSegmentStatus(data map[string]any, create bool) error {
	raw, ok := data["status"]
	if !ok || raw == nil || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			data["status"] = "active"
		}
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if status != "active" && status != "inactive" {
		return apperr.Validation("status must be active or inactive")
	}
	data["status"] = status
	return nil
}

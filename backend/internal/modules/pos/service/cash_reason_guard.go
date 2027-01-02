package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cashReason is a catalog label for a drawer movement. It stores no amount.
type cashReason struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	ReasonType string `json:"reason_type"`
	IsActive   bool   `json:"is_active"`
}

var cashReasonTypes = map[string]struct{}{
	"cash_in": {}, "cash_out": {}, "both": {},
}

// newCashTransactionReasonService validates cash reasons. A save may set
// active or inactive. A blank create becomes active. A reason has no status
// and cannot carry an amount.
func newCashTransactionReasonService(deps pluginkit.ServiceDeps) *crud.BaseService[cashReason] {
	cfg := crud.EntityConfigFor("CashTransactionReason", "pos")
	var svc *crud.BaseService[cashReason]
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeCashReasonCreate(ctx, data); err != nil {
			return err
		}
		return rejectDuplicateCashReason(ctx, svc, "", data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := normalizeCashReasonUpdate(ctx, id, data); err != nil {
			return err
		}
		return rejectDuplicateCashReason(ctx, svc, id, data)
	}
	svc = crud.NewBaseServiceFromDeps[cashReason](cfg, deps)
	return svc
}

// cashReasonListLimit bounds the duplicate scan; a company keeps a handful of reasons.
const cashReasonListLimit = 500

// rejectDuplicateCashReason refuses a label another reason of the company
// already uses (trimmed, case-insensitive): the till lists reasons by label,
// so two alike are indistinguishable there.
func rejectDuplicateCashReason(ctx context.Context, svc *crud.BaseService[cashReason], id string, data map[string]any) error {
	label := strings.TrimSpace(crud.Stringify(data["label"]))
	if svc == nil || label == "" {
		return nil
	}
	filters := map[string]any{}
	companyID := strings.TrimSpace(crud.Stringify(data["company_id"]))
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, _, err := svc.List(ctx, filters, cashReasonListLimit, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if crud.Stringify(row["id"]) == id {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(crud.Stringify(row["label"])), label) {
			return apperr.Conflict("A cash reason with this name already exists.")
		}
	}
	return nil
}

func normalizeCashReasonCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("cash reason data is required")
	}
	if err := rejectCashReasonMoney(data); err != nil {
		return err
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "label", Message: "label is required"},
		{Field: "reason_type", Message: "reason_type is required"},
	}, false); err != nil {
		return err
	}
	if err := normalizeCashReasonType(data, true); err != nil {
		return err
	}
	return normalizeCashReasonActive(data, true)
}

func normalizeCashReasonUpdate(_ context.Context, _ string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("cash reason data is required")
	}
	if err := rejectCashReasonMoney(data); err != nil {
		return err
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "label", Message: "label is required"},
		{Field: "reason_type", Message: "reason_type is required"},
	}, true); err != nil {
		return err
	}
	if err := normalizeCashReasonType(data, false); err != nil {
		return err
	}
	return normalizeCashReasonActive(data, false)
}

func rejectCashReasonMoney(data map[string]any) error {
	if _, ok := data["status"]; ok {
		return apperr.Validation("a cash reason has no status; use is_active")
	}
	if _, ok := data["amount"]; ok {
		return apperr.Validation("a cash reason cannot carry an amount")
	}
	return nil
}

func normalizeCashReasonType(data map[string]any, required bool) error {
	raw, ok := data["reason_type"]
	if !ok {
		if required {
			return apperr.Validation("reason_type is required")
		}
		return nil
	}
	kind := strings.ToLower(strings.TrimSpace(crud.Stringify(raw)))
	if _, known := cashReasonTypes[kind]; !known {
		return apperr.Validation("reason_type must be cash_in, cash_out, or both")
	}
	data["reason_type"] = kind
	return nil
}

func normalizeCashReasonActive(data map[string]any, create bool) error {
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}

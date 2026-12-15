package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// leaveBalanceReader serves LeaveBalance reads (the generic list and record
// endpoints; balances stay read-only) with available_days: what the employee
// can take of the year's balance by today. It differs from balance only for a
// monthly-accruing leave type, whose not-yet-earned months are held back.
type leaveBalanceReader struct {
	crud.Service
	svc *DefaultService
}

// LeaveBalances is the LeaveBalance read service.
func (s *DefaultService) LeaveBalances() crud.Service {
	return leaveBalanceReader{
		Service: crud.NewCompositeServiceFromDeps(crud.EntityConfig{EntityName: "LeaveBalance", Module: "hr"}, s.deps),
		svc:     s,
	}
}

func (r leaveBalanceReader) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := r.Service.List(ctx, filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return r.svc.withAvailableDays(ctx, rows), total, nil
}

func (r leaveBalanceReader) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	rows, err := r.Service.ListData(ctx, filters, limit, offset)
	if err != nil {
		return nil, err
	}
	return r.svc.withAvailableDays(ctx, rows), nil
}

func (r leaveBalanceReader) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	rows, total, remaining, err := r.Service.ListWithCursor(ctx, filters, limit, cursor)
	if err != nil {
		return nil, 0, 0, err
	}
	return r.svc.withAvailableDays(ctx, rows), total, remaining, nil
}

func (r leaveBalanceReader) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	res, err := r.Service.QueryPage(ctx, params)
	if err != nil {
		return res, err
	}
	res.Items = r.svc.withAvailableDays(ctx, res.Items)
	for key, group := range res.Groups {
		res.Groups[key] = r.svc.withAvailableDays(ctx, group)
	}
	return res, nil
}

func (r leaveBalanceReader) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := r.Service.Get(ctx, id)
	if err != nil || row == nil {
		return row, err
	}
	return r.svc.withAvailableDays(ctx, []map[string]any{row})[0], nil
}

// withAvailableDays sets available_days on balance rows that carry what it is
// computed from. A row whose leave type or employee cannot be read keeps
// balance as its available days: the read itself must not fail over it.
func (s *DefaultService) withAvailableDays(ctx context.Context, rows []map[string]any) []map[string]any {
	today := s.companyToday(ctx)
	leaveTypes := map[string]map[string]any{}
	for _, row := range rows {
		balance, hasBalance := row["balance"]
		typeID := strings.TrimSpace(conv.AsString(row["leave_type_id"]))
		employeeID := strings.TrimSpace(conv.AsString(row["employee_id"]))
		year := int(conv.ToFloat64(row["year"]))
		if !hasBalance || typeID == "" || employeeID == "" || year == 0 {
			continue
		}
		row["available_days"] = conv.ToFloat64(balance)
		lt, seen := leaveTypes[typeID]
		if !seen {
			lt, _ = s.leaveType(ctx, typeID)
			leaveTypes[typeID] = lt
		}
		if lt == nil || !strings.EqualFold(conv.AsString(lt["accrual_method"]), accrualMonthly) {
			continue
		}
		if available, _, err := s.leaveAvailable(ctx, employeeID, lt, row, year, leaveAsOf(today, year)); err == nil {
			row["available_days"] = available
		}
	}
	return rows
}

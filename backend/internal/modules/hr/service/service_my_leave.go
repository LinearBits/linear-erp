package service

import (
	"context"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// myLeaveRequestLimit bounds the requests My Profile lists (shown newest first).
const myLeaveRequestLimit = 100

// GetMyLeave returns the caller's own leave: the active leave types of the
// company, the caller's balances for the year and their requests. It needs no
// HR permission: everyone requests and withdraws their own leave.
func (s *DefaultService) GetMyLeave(ctx context.Context, req types.MyLeaveRequest) (*types.MyLeaveResponse, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	year := req.Year
	if year == 0 {
		year = s.companyToday(ctx).Year()
	}
	if year < 2000 || year > 2100 {
		return nil, apperr.Validation("year must be a calendar year")
	}
	scope := tenant.FromContext(ctx)
	company := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true}
	out := &types.MyLeaveResponse{Year: year, LeaveTypes: []types.MyLeaveType{}, Balances: []types.MyLeaveBalance{}, Requests: []types.LeaveRequestResponse{}}

	leaveTypes, _, err := s.deps.CRUD.List(ctx, "LeaveType", withFilter(company, "__full_row", true), 200, 0)
	if err != nil {
		return nil, err
	}
	allTypes := map[string]map[string]any{}
	activeTypes := map[string]map[string]any{}
	for _, lt := range leaveTypes {
		allTypes[conv.AsString(lt["id"])] = lt
		if active, ok := lt["is_active"].(bool); ok && !active {
			continue
		}
		paid, _ := lt["is_paid"].(bool)
		method := strings.TrimSpace(conv.AsString(lt["accrual_method"]))
		if method == "" {
			method = accrualNone
		}
		activeTypes[conv.AsString(lt["id"])] = lt
		out.LeaveTypes = append(out.LeaveTypes, types.MyLeaveType{
			ID: conv.AsString(lt["id"]), Name: conv.AsString(lt["name"]), IsPaid: paid,
			DaysPerYear: conv.ToFloat64(lt["days_per_year"]), AccrualMethod: method,
		})
	}
	sort.Slice(out.LeaveTypes, func(i, j int) bool { return out.LeaveTypes[i].Name < out.LeaveTypes[j].Name })

	own := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID, "__skip_total": true}
	balances, _, err := s.deps.CRUD.List(ctx, "LeaveBalance", withFilter(own, "year", year), 200, 0)
	if err != nil {
		return nil, err
	}
	// What is available is what is earned by today (see leaveAsOf).
	asOf := leaveAsOf(s.companyToday(ctx), year)
	hasRow := map[string]bool{}
	for _, b := range balances {
		if conv.AsString(b["employee_id"]) != employeeID || int(conv.ToFloat64(b["year"])) != year {
			continue
		}
		typeID := conv.AsString(b["leave_type_id"])
		hasRow[typeID] = true
		available := conv.ToFloat64(b["balance"])
		if lt := allTypes[typeID]; lt != nil {
			if available, _, err = s.leaveAvailable(ctx, employeeID, lt, b, year, asOf); err != nil {
				return nil, err
			}
		}
		out.Balances = append(out.Balances, types.MyLeaveBalance{
			LeaveTypeID: typeID, Year: year,
			Balance: conv.ToFloat64(b["balance"]), UsedDays: conv.ToFloat64(b["used_days"]), Available: available,
		})
	}
	// A paid type the caller has not used yet this year: its entitlement.
	for _, t := range out.LeaveTypes {
		if hasRow[t.ID] || !t.IsPaid {
			continue
		}
		acc, err := s.leaveAccrualFor(ctx, activeTypes[t.ID], employeeID)
		if err != nil {
			return nil, err
		}
		carry, err := s.leaveCarryIn(ctx, employeeID, activeTypes[t.ID], year)
		if err != nil {
			return nil, err
		}
		out.Balances = append(out.Balances, types.MyLeaveBalance{
			LeaveTypeID: t.ID, Year: year, Balance: money.Round(acc.entitlement(year)+carry, leaveDayDecimals),
			Available: money.Round(acc.accrued(year, asOf)+carry, leaveDayDecimals),
		})
	}

	// Lists come in id order: the newest requests are known only once every
	// page of the caller's requests is read.
	requests, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.deps.CRUD.List(ctx, "LeaveRequest", withFilter(own, "__skip_total", true), limit, offset)
		return page, err
	})
	if err != nil {
		return nil, err
	}
	for _, row := range requests {
		if conv.AsString(row["employee_id"]) != employeeID {
			continue
		}
		r, err := leaveResponse(row)
		if err != nil {
			return nil, err
		}
		r.RejectionReason = strings.TrimSpace(conv.AsString(row["rejection_reason"]))
		out.Requests = append(out.Requests, *r)
	}
	sort.SliceStable(out.Requests, func(i, j int) bool {
		return out.Requests[i].StartDate.After(out.Requests[j].StartDate) ||
			(out.Requests[i].StartDate.Equal(out.Requests[j].StartDate) && out.Requests[i].CreatedAt.After(out.Requests[j].CreatedAt))
	})
	if len(out.Requests) > myLeaveRequestLimit {
		out.Requests = out.Requests[:myLeaveRequestLimit]
	}
	return out, nil
}

func withFilter(base map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(base)+1)
	for k, v := range base {
		out[k] = v
	}
	out[key] = value
	return out
}

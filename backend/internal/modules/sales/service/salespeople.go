package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Salesperson is somebody a sale can be put down to.
type Salesperson struct {
	EmployeeID     string `json:"employee_id"`
	Name           string `json:"name"`
	EmployeeNumber string `json:"employee_number,omitempty"`
}

// ListSalespeople lists the employees of the company who work there now, by
// name, for the till to ask who sold an order. It tells nothing else about
// them: a cashier may not read the employee list.
func (s *DefaultService) ListSalespeople(ctx context.Context, _ struct{}) ([]Salesperson, error) {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return nil, tenant.MissingCompanyScopeError("employee")
	}
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.Repo().List(ctx, "Employee", pagination.SkipTotal(map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"__fields": []string{"id", "company_id", "full_name", "first_name", "last_name", "employee_number", "employment_status", "termination_date"},
		}), limit, offset)
		return page, err
	})
	if err != nil {
		return nil, apperr.Internal("read the staff list", err)
	}
	now := s.deps.Now(ctx)
	out := make([]Salesperson, 0, len(rows))
	for _, row := range rows {
		name := plugincaps.EmployeeDisplayName(row)
		if name == "" || !identity.EmployeeWorksTill(ctx, s.Repo(), row, now) {
			continue
		}
		out = append(out, Salesperson{
			EmployeeID: conv.AsString(row["id"]), Name: name,
			EmployeeNumber: strings.TrimSpace(conv.AsString(row["employee_number"])),
		})
	}
	slices.SortFunc(out, func(a, b Salesperson) int {
		if by := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); by != 0 {
			return by
		}
		return strings.Compare(a.EmployeeID, b.EmployeeID)
	})
	return out, nil
}

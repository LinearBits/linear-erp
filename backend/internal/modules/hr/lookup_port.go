package hr

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type employeeReader interface {
	Employees() crud.Service
}

// NewHRLookupPort adapts the HR service to plugincaps.HRLookupPort.
func NewHRLookupPort(svc employeeReader) plugincaps.HRLookupPort {
	return &hrLookupPort{svc: svc}
}

type hrLookupPort struct {
	svc employeeReader
}

func (p *hrLookupPort) GetEmployee(ctx context.Context, tenantID, companyID, employeeID string) (map[string]any, error) {
	tenantID, companyID, err := lookupScope(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	if employeeID == "" {
		return nil, apperr.Validation("employee_id is required")
	}

	row, err := p.svc.Employees().Get(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFoundMsg("employee not found")
	}

	// Enforce tenant/company isolation to prevent cross-tenant lookup
	rowTenant := strings.TrimSpace(conv.AsString(row["tenant_id"]))
	if tenantID != "" && rowTenant != "" && rowTenant != tenantID {
		return nil, apperr.NotFound("Employee", employeeID)
	}
	rowCompany := strings.TrimSpace(conv.AsString(row["company_id"]))
	if companyID != "" && rowCompany != "" && rowCompany != companyID {
		return nil, apperr.NotFound("Employee", employeeID)
	}

	return row, nil
}

func (p *hrLookupPort) FindEmployeeByUser(ctx context.Context, tenantID, companyID, userID string) (map[string]any, error) {
	tenantID, companyID, err := lookupScope(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, apperr.Validation("user_id is required")
	}

	rows, _, err := p.svc.Employees().List(ctx, map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"user_id":    userID,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFoundMsg("employee not found")
	}
	return rows[0], nil
}

func (p *hrLookupPort) ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	merged := make(map[string]any, len(filters)+2)
	for k, v := range filters {
		merged[k] = v
	}
	tenantID, companyID, err := lookupScope(ctx, conv.AsString(merged["tenant_id"]), conv.AsString(merged["company_id"]))
	if err != nil {
		return nil, 0, err
	}
	merged["tenant_id"] = tenantID
	merged["company_id"] = companyID
	return p.svc.Employees().List(ctx, merged, limit, offset)
}

func lookupScope(ctx context.Context, tenantID, companyID string) (string, string, error) {
	if tenantID == "" || companyID == "" {
		scope := tenant.FromContext(ctx)
		if tenantID == "" {
			tenantID = scope.TenantID
		}
		if companyID == "" {
			companyID = scope.CompanyID
		}
	}
	if tenantID == "" || companyID == "" {
		return "", "", apperr.BadRequest("tenant_id and company_id are required")
	}
	return tenantID, companyID, nil
}

var _ plugincaps.HRLookupPort = (*hrLookupPort)(nil)

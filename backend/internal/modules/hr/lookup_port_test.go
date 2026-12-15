package hr

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type mockEmployeeCRUD struct {
	crud.Service
	row map[string]any
}

func (m *mockEmployeeCRUD) Get(_ context.Context, id string) (map[string]any, error) {
	if m.row == nil || m.row["id"] != id {
		return nil, nil
	}
	return m.row, nil
}

type mockEmployeeReader struct {
	employees *mockEmployeeCRUD
}

func (m *mockEmployeeReader) Employees() crud.Service { return m.employees }

func TestHRLookupPortGetEmployee(t *testing.T) {
	t.Run("matching scope", func(t *testing.T) {
		svc := &mockEmployeeReader{
			employees: &mockEmployeeCRUD{
				row: map[string]any{
					"id":         "emp-1",
					"full_name":  "Jane Doe",
					"tenant_id":  "tenant-1",
					"company_id": "company-1",
				},
			},
		}
		port := NewHRLookupPort(svc)

		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "tenant-1",
			CompanyID: "company-1",
		})
		row, err := port.GetEmployee(ctx, "", "", "emp-1")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if row["full_name"] != "Jane Doe" {
			t.Fatalf("expected employee Jane Doe, got %v", row["full_name"])
		}
	})

	t.Run("mismatched scope", func(t *testing.T) {
		svc := &mockEmployeeReader{
			employees: &mockEmployeeCRUD{
				row: map[string]any{
					"id":         "emp-1",
					"full_name":  "Jane Doe",
					"tenant_id":  "tenant-2",
					"company_id": "company-2",
				},
			},
		}
		port := NewHRLookupPort(svc)

		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "tenant-1",
			CompanyID: "company-1",
		})
		_, err := port.GetEmployee(ctx, "", "", "emp-1")
		if err == nil {
			t.Fatal("expected error due to tenant mismatch, got nil")
		}
	})
}

var _ plugincaps.HRLookupPort = (*hrLookupPort)(nil)

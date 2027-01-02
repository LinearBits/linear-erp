package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A customer has one active contract on any day: a draft whose days overlap
// an active contract is not activated; one that starts after it ends is.
func TestActivateContractRefusesAnOverlappingActiveContract(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end any
		wantErr    bool
	}{
		{"overlapping", "2026-06-01", "2027-05-31", true},
		{"open-ended, starting inside", "2026-12-31", nil, true},
		{"after the active one ends", "2027-01-01", "2027-12-31", false},
		{"stored as a time, after it ends", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock, ctx := withStoredContract(t, map[string]any{
				"id": "draft", "tenant_id": "t1", "company_id": "c1", "contract_number": "B2B-2",
				"customer_id": "cust-1", "status": "draft", "start_date": tc.start, "end_date": tc.end,
			})
			mock.Seed(b2btypes.EntityB2bContract,
				map[string]any{"id": "current", "tenant_id": "t1", "company_id": "c1", "contract_number": "B2B-1",
					"customer_id": "cust-1", "status": "active", "start_date": "2026-01-01", "end_date": "2026-12-31"},
				map[string]any{"id": "other-customer", "tenant_id": "t1", "company_id": "c1", "contract_number": "B2B-9",
					"customer_id": "cust-2", "status": "active"},
				map[string]any{"id": "ended", "tenant_id": "t1", "company_id": "c1", "contract_number": "B2B-0",
					"customer_id": "cust-1", "status": "terminated"})
			reg := functions.NewRegistry()
			RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(mock))))
			_, err := reg.Dispatch(ctx, "activateContract", json.RawMessage(`{"id":"draft"}`))
			if tc.wantErr != apperr.IsConflict(err) || (!tc.wantErr && err != nil) {
				t.Fatalf("activate: err %v, want conflict %v", err, tc.wantErr)
			}
			stored, _ := mock.Get(ctx, b2btypes.EntityB2bContract, "draft")
			if want := map[bool]string{true: "draft", false: "active"}[tc.wantErr]; stored["status"] != want {
				t.Fatalf("stored status %v, want %s", stored["status"], want)
			}
		})
	}
}

func TestActivateContractDetectsOverlapBeyondFirstPage(t *testing.T) {
	mock, ctx := withStoredContract(t, map[string]any{
		"id": "draft", "tenant_id": "t1", "company_id": "c1", "contract_number": "B2B-NEW",
		"customer_id": "cust-1", "status": "draft", "start_date": "2027-06-01", "end_date": "2027-06-30",
	})
	rows := make([]map[string]any, 0, int(overlapPageSize)+1)
	for i := range int(overlapPageSize) {
		day := fmt.Sprintf("2026-%02d-%02d", (i/28)+1, (i%28)+1)
		rows = append(rows, map[string]any{
			"id": fmt.Sprintf("past-%03d", i), "tenant_id": "t1", "company_id": "c1",
			"contract_number": fmt.Sprintf("B2B-%03d", i), "customer_id": "cust-1",
			"status": "active", "start_date": day, "end_date": day,
		})
	}
	rows = append(rows, map[string]any{
		"id": "page2-overlap", "tenant_id": "t1", "company_id": "c1",
		"contract_number": "B2B-PAGE2", "customer_id": "cust-1",
		"status": "active", "start_date": "2027-06-10", "end_date": "2027-06-20",
	})
	mock.Seed(b2btypes.EntityB2bContract, rows...)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(mock))))
	_, err := reg.Dispatch(ctx, "activateContract", json.RawMessage(`{"id":"draft"}`))
	if !apperr.IsConflict(err) {
		t.Fatalf("activate past-page-1 overlap: err %v, want conflict", err)
	}
	if stored, _ := mock.Get(ctx, b2btypes.EntityB2bContract, "draft"); stored["status"] != "draft" {
		t.Fatalf("stored status %v, want draft", stored["status"])
	}
}

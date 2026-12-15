package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRecordSaleTip(t *testing.T) {
	cases := []struct {
		name      string
		tip       float64
		cashierID string
		wantErr   bool
		wantEntry bool
	}{
		{name: "no tip records nothing", tip: 0, cashierID: ""},
		{name: "tip owed to the cashier", tip: 3, cashierID: "emp-1", wantEntry: true},
		{name: "tip without a cashier is rejected", tip: 3, cashierID: "  ", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
			err := (&DefaultService{}).recordSaleTip(ctx, crud.NewCRUDPort(repo), saleParams{
				TenantID: "t-1", CompanyID: "c-1", SaleID: "sale-1", InvoiceNumber: "INV-1",
				TipAmount: dec(tc.tip), CashierID: tc.cashierID, SessionID: "sess-1", Currency: "USD", PaymentMethod: "cash",
				Now: time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC),
			})
			if tc.wantErr {
				if !apperr.IsBadRequest(err) {
					t.Fatalf("err = %v, want a validation error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			rows, _, err := repo.List(ctx, entityTipEntry, map[string]any{"sale_id": "sale-1"}, 10, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantEntry {
				if len(rows) != 0 {
					t.Fatalf("entries = %+v, want none", rows)
				}
				return
			}
			if len(rows) != 1 || rows[0]["employee_id"] != "emp-1" || rows[0]["cashier_session_id"] != "sess-1" || rows[0]["status"] != tipStatusUnpaid || rows[0]["tip_date"] != "2026-09-20" {
				t.Fatalf("entries = %+v", rows)
			}
		})
	}
}

// A tip taken after midnight in the company's timezone belongs to that day,
// whatever day it still is in UTC.
func TestRecordSaleTipDatesTheTipInTheCompanyTimezone(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c-1", "tenant_id": "t-1", "timezone": "Africa/Cairo"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	if err := (&DefaultService{}).recordSaleTip(ctx, crud.NewCRUDPort(repo), saleParams{
		TenantID: "t-1", CompanyID: "c-1", SaleID: "sale-1", InvoiceNumber: "INV-1",
		TipAmount: dec(3), CashierID: "emp-1", Currency: "EGP", PaymentMethod: "cash",
		Now: time.Date(2026, 9, 20, 22, 30, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := repo.List(ctx, entityTipEntry, map[string]any{"sale_id": "sale-1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("entries = %+v, err = %v", rows, err)
	}
	if rows[0]["tip_date"] != "2026-09-21" {
		t.Fatalf("tip_date = %v, want 2026-09-21 (00:30 or later in Cairo)", rows[0]["tip_date"])
	}
}

func TestVoidSaleTips(t *testing.T) {
	cases := []struct {
		name       string
		status     string
		wantErr    bool
		wantStatus string
	}{
		{name: "unpaid tip is voided", status: tipStatusUnpaid, wantStatus: tipStatusVoided},
		{name: "paid tip stops the void", status: tipStatusPaid, wantErr: true, wantStatus: tipStatusPaid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed(entityTipEntry, map[string]any{
				"id": "tip-1", "tenant_id": "t-1", "company_id": "c-1", "sale_id": "sale-1",
				"employee_id": "emp-1", "amount": 3.0, "status": tc.status,
			})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
			err := (&DefaultService{}).voidSaleTips(ctx, crud.NewCRUDPort(repo), "t-1", "c-1", "sale-1", "u-1", "customer changed mind")
			if tc.wantErr != apperr.IsConflict(err) || (!tc.wantErr && err != nil) {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			row, err := repo.Get(ctx, entityTipEntry, "tip-1")
			if err != nil {
				t.Fatal(err)
			}
			if row["status"] != tc.wantStatus {
				t.Fatalf("status = %v, want %s", row["status"], tc.wantStatus)
			}
		})
	}
}

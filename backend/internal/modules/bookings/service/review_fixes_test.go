package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type reviewStaticInvoices struct {
	got map[string]any
}

func (r *reviewStaticInvoices) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	r.got = data
	return map[string]any{"id": "inv-rev-1", "invoice_number": "INV-REV-1"}, nil
}

func TestBillBookingPersistsComputedPriceOnAppointment(t *testing.T) {
	own := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t-1", "c-1"
		return row
	}
	deps, repo := depstest.Stored(t, "Appointment", own(map[string]any{
		"id": "ap-noprice", "status": "completed", "customer_id": "cu-1",
		"service_id": "svc-cut", "appointment_start": "2026-12-20T10:00:00Z",
	}))
	crud.Register(entityAppointment, crud.NewEntityService(entityAppointment, "bookings", deps))
	deps.Registry.Register(plugincaps.CapAuthorization, allowInvoiceAuthz{})
	repo.Seed("Company", map[string]any{"id": "c-1", "tenant_id": "t-1", "currency": "USD"})
	repo.Seed("BookingService", own(map[string]any{
		"id": "svc-cut", "name": "Haircut", "price": 65.0, "product_id": "prod-cut",
	}))
	svc := New(deps)
	svc.invoices = &reviewStaticInvoices{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)

	ctx := tenant.WithScope(txContext(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	raw, _ := json.Marshal(map[string]any{"id": "ap-noprice"})
	if _, err := reg.Dispatch(ctx, "billBooking", raw); err != nil {
		t.Fatalf("Dispatch billBooking: %v", err)
	}
	stored, err := repo.Get(ctx, "Appointment", "ap-noprice")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if stored["price"] != 65.0 || stored["invoice_id"] != "inv-rev-1" {
		t.Fatalf("expected persisted price 65.0 and invoice_id on stored, got %+v", stored)
	}
}

func TestSettleCancellationAcceptsUSAndUKCancelledSpelling(t *testing.T) {
	own := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t-1", "c-1"
		return row
	}
	deps, repo := depstest.Stored(t, "Appointment",
		own(map[string]any{
			"id": "ap-us", "status": "canceled", "price": 50.0, "currency": "USD",
			"appointment_start":   "2026-12-20T10:00:00Z",
			"cancellation_status": "open", "cancellation_fee": 15.0, "cancellation_refund_percent": 50.0,
		}),
		own(map[string]any{
			"id": "ap-uk", "status": "cancelled", "price": 50.0, "currency": "USD",
			"appointment_start":   "2026-12-20T10:00:00Z",
			"cancellation_status": "open", "cancellation_fee": 15.0, "cancellation_refund_percent": 50.0,
		}),
	)
	deps.Registry.Register(plugincaps.CapAuthorization, allowInvoiceAuthz{})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	for _, id := range []string{"ap-us", "ap-uk"} {
		raw, _ := json.Marshal(map[string]any{
			"id": id, "outcome": "forgive_cancellation", "reason": "courtesy",
		})
		if _, err := reg.Dispatch(ctx, "settleBookingCancellation", raw); err != nil {
			t.Fatalf("%s: Dispatch settleBookingCancellation: %v", id, err)
		}
		row, err := repo.Get(ctx, "Appointment", id)
		if err != nil {
			t.Fatalf("%s: Get: %v", id, err)
		}
		if row["cancellation_status"] != "waived" {
			t.Fatalf("%s: cancellation_status = %v, want waived", id, row["cancellation_status"])
		}
	}
}

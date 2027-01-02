package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestOrderQuantityDoesNotReturnNegativeZero(t *testing.T) {
	in := steady(10)
	in.MaxStock = 20
	q := in.orderQuantity(5, 25)
	if q != 0 || math.Signbit(q) {
		t.Fatalf("orderQuantity = %v (signbit=%v), want +0.0", q, math.Signbit(q))
	}
}

func TestFollowReconcilesZeroSuggestedQuantityUrgencyAndExpedite(t *testing.T) {
	inFollow := steady(5)
	inFollow.LeadTimeDays = 1
	inFollow.Receipts = []Receipt{{Quantity: 25, Due: date("2026-09-15")}} // breach on 09-06, slack=4 => order_now
	inFollow.MaxStock = 25
	p := Plan(inFollow)
	if p.Urgency != UrgencyOrderNow {
		t.Fatalf("precondition urgency = %q, want order_now", p.Urgency)
	}
	got := p.follow(plugincaps.ReorderAdvice{Level: 15, SuggestedQuantity: 10}, inFollow) // 10 - 25 on order => 0
	if got.SuggestedQuantity != 0 || !got.Expedite {
		t.Fatalf("got qty=%v expedite=%v, want 0 and true for late receipt", got.SuggestedQuantity, got.Expedite)
	}

	// Same setup but receipt arrives before breach day -> not late, not capped, 0 to order => covered.
	inEarly := steady(10)
	inEarly.LeadTimeDays = 1
	inEarly.Receipts = []Receipt{{Quantity: 25, Due: date("2026-09-09")}}
	pEarly := PlanResult{Urgency: UrgencyOrderNow, OnOrder: 25, OrderUpTo: 38, Position: 35, BufferBreach: ptrTime(date("2026-09-11"))}
	gotEarly := pEarly.follow(plugincaps.ReorderAdvice{Level: 15, SuggestedQuantity: 10}, inEarly)
	if gotEarly.SuggestedQuantity != 0 || gotEarly.Urgency != UrgencyCovered || gotEarly.OrderBy != nil {
		t.Fatalf("got %+v, want covered with nil OrderBy", gotEarly)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

type tzQueryRow struct{ val string }

func (r tzQueryRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.val
	return nil
}

type tzDBTX struct{ tz string }

func (db tzDBTX) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (db tzDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (db tzDBTX) QueryRow(context.Context, string, ...any) pgx.Row        { return tzQueryRow{val: db.tz} }

func TestCompanyLocationRejectsLocalAndTrimsName(t *testing.T) {
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001", CompanyID: "c1"}}
	loc, err := companyLocation(context.Background(), tzDBTX{tz: "Local"}, scope)
	if err != nil {
		t.Fatal(err)
	}
	if loc != time.UTC {
		t.Fatalf("companyLocation(Local) = %v, want UTC", loc)
	}
	loc2, err := companyLocation(context.Background(), tzDBTX{tz: "  America/New_York  "}, scope)
	if err != nil {
		t.Fatal(err)
	}
	if loc2.String() != "America/New_York" {
		t.Fatalf("companyLocation(America/New_York) = %v", loc2)
	}
}

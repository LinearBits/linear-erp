package loyalty

import (
	"context"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSaleEarnableAmount(t *testing.T) {
	tests := []struct {
		name    string
		net     float64
		tenders []saleTender
		method  string
		want    float64
	}{
		{"cash only earns on the full net", 100, []saleTender{{"cash", 114}}, "cash", 100},
		{"gift card half of the payment", 100, []saleTender{{"card", 57}, {"gift_card", 57}}, "split", 50},
		{"points and store credit earn nothing", 100, []saleTender{{"loyalty_points", 14}, {"store_credit", 100}}, "split", 0},
		{"on-account credit still earns", 100, []saleTender{{"account_credit", 114}}, "account_credit", 100},
		{"cancelled or zero lines ignored", 80, []saleTender{{"cash", 0}, {"card", 92}}, "card", 80},
		{"no tender rows: earning method", 100, nil, "cash", 100},
		{"no tender rows: gift card method", 100, nil, "gift_card", 0},
		{"zero net", 0, []saleTender{{"cash", 10}}, "cash", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := saleEarnableAmount(tt.net, tt.tenders, tt.method); math.Abs(got-tt.want) > 1e-9 {
				t.Fatalf("saleEarnableAmount = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReturnedShare(t *testing.T) {
	sale := map[string]any{"total": 114.0, "tax": 14.0}
	tests := []struct {
		name string
		ret  map[string]any
		sale map[string]any
		want float64
	}{
		{"quarter returned", map[string]any{"total": 28.5, "tax": 3.5}, sale, 0.25},
		{"full return", map[string]any{"total": 114.0, "tax": 14.0}, sale, 1},
		{"capped at the whole sale", map[string]any{"total": 200.0, "tax": 0.0}, sale, 1},
		{"subtotal fallback", map[string]any{"subtotal": "50"}, sale, 0.5},
		{"nothing refunded", map[string]any{"total": 0.0}, sale, 0},
		{"zero-value sale", map[string]any{"total": 10.0}, map[string]any{"total": 0.0}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := returnedShare(tt.ret, tt.sale); math.Abs(got-tt.want) > 1e-9 {
				t.Fatalf("returnedShare = %v, want %v", got, tt.want)
			}
		})
	}
}

type reverseReturnCall struct {
	tenantID, customerID, saleID, returnID string
	share                                  float64
	restore                                bool
}

type recordingService struct {
	loyaltytypes.Service
	calls   []reverseReturnCall
	awarded []float64
	tiers   []string
}

func (s *recordingService) AwardPoints(_ context.Context, _, _ string, points float64, _, _ string) error {
	s.awarded = append(s.awarded, points)
	return nil
}

func (s *recordingService) MoveToTier(_ context.Context, _, _, tier string) error {
	s.tiers = append(s.tiers, tier)
	return nil
}

func (s *recordingService) ReverseReturn(_ context.Context, tenantID, customerID, saleID, returnID string, share float64, restore bool) error {
	s.calls = append(s.calls, reverseReturnCall{tenantID, customerID, saleID, returnID, share, restore})
	return nil
}

func TestRedeemIsDiscount(t *testing.T) {
	tests := []struct {
		name    string
		tenders []saleTender
		method  string
		want    bool
	}{
		{"points paid as a tender come back through the refund", []saleTender{{"cash", 90}, {"loyalty_points", 10}}, "split", false},
		{"no loyalty tender: points bought a discount", []saleTender{{"cash", 90}}, "cash", true},
		{"zero loyalty line is not a tender", []saleTender{{"cash", 90}, {"loyalty_points", 0}}, "cash", true},
		{"no tender rows, loyalty method", nil, "loyalty_points", false},
		{"no tender rows, cash method", nil, "cash", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redeemIsDiscount(tt.tenders, tt.method); got != tt.want {
				t.Fatalf("redeemIsDiscount = %v, want %v", got, tt.want)
			}
		})
	}
}

// leanReturnListCRUD lists returns as the entity repository does: without
// tax and subtotal unless the caller names the fields it reads (__fields).
type leanReturnListCRUD struct{ plugincaps.CRUDPort }

func (p leanReturnListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	fields, _ := filters["__fields"].([]string)
	rows, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if err != nil || entity != "Return" {
		return rows, total, err
	}
	for i, row := range rows {
		projected := make(map[string]any, len(row))
		for key, value := range row {
			if slices.Contains(fields, key) || (len(fields) == 0 && key != "tax" && key != "subtotal") {
				projected[key] = value
			}
		}
		rows[i] = projected
	}
	return rows, total, nil
}

func TestOnReturnCompleted(t *testing.T) {
	const tenantID = "tenant-1"
	loyaltyTender := map[string]any{"id": "pay-2", "tenant_id": tenantID, "company_id": "co-1", "reference_type": "sale", "reference_id": "sale-1",
		"payment_type": "sale_payment", "payment_method": "loyalty_points", "amount": 14.0, "status": "completed"}
	tests := []struct {
		name      string
		ret       map[string]any
		payments  []map[string]any
		eventCo   string
		wantCalls []reverseReturnCall
	}{
		{
			name:      "completed return reverses the sale customer's share and restores discount points",
			ret:       map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "customer_id": "other", "status": "completed", "total": 57.0, "tax": 7.0},
			eventCo:   "co-1",
			wantCalls: []reverseReturnCall{{tenantID, "cust-1", "sale-1", "ret-1", 0.5, true}},
		},
		{
			name:      "points paid as a tender are not restored",
			ret:       map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "completed", "total": 57.0, "tax": 7.0},
			payments:  []map[string]any{loyaltyTender},
			eventCo:   "co-1",
			wantCalls: []reverseReturnCall{{tenantID, "cust-1", "sale-1", "ret-1", 0.5, false}},
		},
		{
			name:    "pending return is ignored",
			ret:     map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "pending", "total": 57.0, "tax": 7.0},
			eventCo: "co-1",
		},
		{
			name:    "voided return flag is ignored even with completed status",
			ret:     map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "completed", "voided": true, "total": 57.0, "tax": 7.0},
			eventCo: "co-1",
		},
		{
			name:    "voided_at return is ignored even with completed status",
			ret:     map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "completed", "voided_at": "2026-01-01T00:00:00Z", "total": 57.0, "tax": 7.0},
			eventCo: "co-1",
		},
		{
			name:    "return of another company is not found",
			ret:     map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-2", "sale_id": "sale-1", "status": "completed", "total": 57.0, "tax": 7.0},
			eventCo: "co-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Return", tt.ret)
			repo.Seed("Sale", map[string]any{"id": "sale-1", "tenant_id": tenantID, "company_id": "co-1", "customer_id": "cust-1", "total": 114.0, "tax": 14.0, "payment_method": "split"})
			repo.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": tenantID, "company_id": "co-1", "reference_type": "sale", "reference_id": "sale-1",
				"payment_type": "sale_payment", "payment_method": "cash", "amount": 100.0, "status": "completed"})
			for _, p := range tt.payments {
				repo.Seed("Payment", p)
			}
			reg := pluginkit.NewServiceRegistry()
			deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: leanReturnListCRUD{crud.NewCRUDPort(repo)}, Registry: reg})
			svc := &recordingService{}
			m := NewModule(deps, svc, loyaltysvc.NewDomain(deps))

			err := m.onReturnCompleted(context.Background(), events.Event{
				Type: events.ReturnCompleted, TenantID: tenantID, CompanyID: tt.eventCo, EntityID: "ret-1",
				Payload: map[string]any{"return_id": "ret-1"},
			})
			if err != nil {
				t.Fatalf("onReturnCompleted: %v", err)
			}
			assertReverseCalls(t, svc.calls, tt.wantCalls)
		})
	}
}

// A return that completed before the sale's earn landed is reversed by the
// earn, never with a redeemed-points restore (the return's own event owns that).
func TestReverseEarlierReturns(t *testing.T) {
	const tenantID = "tenant-1"
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{"id": "sale-1", "tenant_id": tenantID, "company_id": "co-1", "customer_id": "cust-1", "total": 114.0, "tax": 14.0})
	repo.Seed("Return", map[string]any{"id": "ret-1", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "completed", "total": 28.5, "tax": 3.5})
	repo.Seed("Return", map[string]any{"id": "ret-2", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-1", "status": "cancelled", "total": 28.5, "tax": 3.5})
	repo.Seed("Return", map[string]any{"id": "ret-3", "tenant_id": tenantID, "company_id": "co-1", "sale_id": "sale-2", "status": "completed", "total": 28.5, "tax": 3.5})
	repo.Seed("Return", map[string]any{"id": "ret-4", "tenant_id": tenantID, "company_id": "co-2", "sale_id": "sale-1", "status": "completed", "total": 28.5, "tax": 3.5})
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: leanReturnListCRUD{crud.NewCRUDPort(repo)}, Registry: reg})
	svc := &recordingService{}
	m := NewModule(deps, svc, loyaltysvc.NewDomain(deps))

	if err := m.reverseEarlierReturns(context.Background(), tenantID, "co-1", "cust-1", "sale-1"); err != nil {
		t.Fatalf("reverseEarlierReturns: %v", err)
	}
	assertReverseCalls(t, svc.calls, []reverseReturnCall{{tenantID, "cust-1", "sale-1", "ret-1", 0.25, false}})
}

func assertReverseCalls(t *testing.T, got, want []reverseReturnCall) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("calls = %+v, want %+v", got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.tenantID != w.tenantID || g.customerID != w.customerID || g.saleID != w.saleID ||
			g.returnID != w.returnID || math.Abs(g.share-w.share) > 1e-9 || g.restore != w.restore {
			t.Fatalf("call = %+v, want %+v", g, w)
		}
	}
}

// What the company's own earn rule decided is written on the document it
// decided about, beside what its checkout stored, also when it gave no points.
// The tier it answered counts once for a document.
func TestAward_TheCompanysOwnRule(t *testing.T) {
	const tenantID = "tenant-1"
	ruled := []logicinvoke.Decision{{Key: "loyalty.calculate", Source: "company", Revision: 1, Outcome: "applied"}}
	pricing := logicinvoke.Decision{Key: "pricing.resolve", Source: "company", Revision: 2, Outcome: "applied"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: "co-1"})
	for _, tt := range []struct {
		name, entity, id string
		quote            plugincaps.LoyaltyEarnQuote
		decisions        []logicinvoke.Decision
		times            int
		wantAwarded      []float64
		wantTiers        []string
		wantReversed     int
		wantDecisions    []logicinvoke.Decision
	}{
		{"points and a tier", "Sale", "open", plugincaps.LoyaltyEarnQuote{Points: 5, MovesTo: "gold"}, ruled, 1, []float64{5}, []string{"gold"}, 1, []logicinvoke.Decision{pricing, ruled[0]}},
		{"no points, still a tier", "Sale", "open", plugincaps.LoyaltyEarnQuote{MovesTo: "gold"}, ruled, 1, nil, []string{"gold"}, 0, []logicinvoke.Decision{pricing, ruled[0]}},
		{"a repeated event", "Invoice", "open", plugincaps.LoyaltyEarnQuote{Points: 5, MovesTo: "gold"}, ruled, 2, []float64{5, 5}, []string{"gold"}, 2, []logicinvoke.Decision{pricing, ruled[0]}},
		{"voided meanwhile", "Invoice", "voided", plugincaps.LoyaltyEarnQuote{Points: 5, MovesTo: "gold"}, ruled, 1, []float64{5}, nil, 1, []logicinvoke.Decision{pricing, ruled[0]}},
		{"no rule of its own", "Sale", "open", plugincaps.LoyaltyEarnQuote{Points: 5}, nil, 1, []float64{5}, nil, 1, []logicinvoke.Decision{pricing}},
		{"no rule and no points", "Sale", "open", plugincaps.LoyaltyEarnQuote{}, nil, 1, nil, nil, 0, []logicinvoke.Decision{pricing}},
		{"the document is gone", "Sale", "gone", plugincaps.LoyaltyEarnQuote{Points: 5}, ruled, 1, []float64{5}, nil, 1, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			for id, status := range map[string]string{"open": "completed", "voided": "voided"} {
				repo.Seed(tt.entity, map[string]any{"id": id, "tenant_id": tenantID, "company_id": "co-1", "status": status,
					"raw_payload": map[string]any{"logic_applied": []any{map[string]any{"key": "pricing.resolve", "source": "company", "revision": 2, "outcome": "applied"}}}})
			}
			deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()})
			svc := &recordingService{}
			m := NewModule(deps, svc, loyaltysvc.NewDomain(deps))
			reversed := 0
			for range tt.times {
				err := m.award(ctx, earned{
					tenantID: tenantID, companyID: "co-1", customerID: "cust-1", entity: tt.entity, refType: "SALE", id: tt.id,
					quote: tt.quote, decisions: tt.decisions,
				}, func(context.Context) error { reversed++; return nil })
				if err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(svc.awarded, tt.wantAwarded) || !slices.Equal(svc.tiers, tt.wantTiers) || reversed != tt.wantReversed {
				t.Fatalf("awarded %v, tiers %v, reversed %d", svc.awarded, svc.tiers, reversed)
			}
			if tt.wantDecisions == nil {
				return
			}
			doc, err := repo.Get(ctx, tt.entity, tt.id)
			if err != nil {
				t.Fatal(err)
			}
			if got := logicinvoke.DecisionsFromPayload(doc["raw_payload"]); !reflect.DeepEqual(got, tt.wantDecisions) {
				t.Fatalf("decisions = %+v, want %+v", got, tt.wantDecisions)
			}
		})
	}
}

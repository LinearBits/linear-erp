package service

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type taxEntryCall struct {
	entityType, entityID, reason string
	lines                        []map[string]any
}

// recordingTaxPort records TaxEntry writes and can fail them.
type recordingTaxPort struct {
	mockTaxPort
	mu        sync.Mutex
	persisted []taxEntryCall
	voided    []taxEntryCall
	err       error
}

func (r *recordingTaxPort) PersistTaxEntriesForOrder(_ context.Context, entityType, entityID string, lines []map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.persisted = append(r.persisted, taxEntryCall{entityType: entityType, entityID: entityID, lines: lines})
	return r.err
}

func (r *recordingTaxPort) VoidTaxEntriesForEntity(_ context.Context, entityType, entityID, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.voided = append(r.voided, taxEntryCall{entityType: entityType, entityID: entityID, reason: reason})
	return r.err
}

func taxLineAmounts(lines []map[string]any) map[string]float64 {
	out := map[string]float64{}
	for _, l := range lines {
		out[l["tax_rule_id"].(string)] += l["tax_amount"].(float64)
	}
	return out
}

func TestReturnTaxEntryLines(t *testing.T) {
	taxes := func(parts ...any) []any {
		out := []any{}
		for i := 0; i < len(parts); i += 2 {
			out = append(out, map[string]any{"tax_rule_id": parts[i], "tax_amount": parts[i+1]})
		}
		return out
	}
	sale := []any{
		map[string]any{"product_id": "p1", "quantity": 4.0, "tax_total": 4.0, "taxes": taxes("vat", 4.0)},
		map[string]any{"product_id": "p2", "variant_id": "red", "quantity": 1.0, "tax_total": 1.0, "taxes": taxes("vat", 1.0)},
		map[string]any{"product_id": "p2", "variant_id": "blue", "quantity": 2.0, "tax_total": 3.0, "taxes": taxes("vat", 2.0, "lux", 1.0)},
		map[string]any{"product_id": "p3", "quantity": 1.0, "tax_total": 3.0},
		map[string]any{"product_id": "p4", "quantity": 3.0, "tax_total": 1.0, "taxes": taxes("vat", 1.0)},
	}
	ret := func(product, variant string, qty, tax float64) map[string]any {
		m := map[string]any{"product_id": product, "quantity_returned": qty, "tax": tax}
		if variant != "" {
			m["variant_id"] = variant
		}
		return m
	}
	tests := []struct {
		name     string
		returned []any
		tax      float64
		want     map[string]float64
	}{
		{
			name:     "books the return line's tax against the sale line's rule",
			returned: []any{ret("p1", "", 1, 1)},
			tax:      1,
			want:     map[string]float64{"vat": -1},
		},
		{
			name:     "splits by each sale line's rule shares and matches the named variant",
			returned: []any{ret("p1", "", 2, 2), ret("p2", "blue", 2, 3)},
			tax:      5,
			want:     map[string]float64{"vat": -4, "lux": -1},
		},
		{
			name:     "scales to the tax the return actually refunded",
			returned: []any{ret("p1", "", 2, 2)},
			tax:      1.5,
			want:     map[string]float64{"vat": -1.5},
		},
		{
			name:     "an unattributed line's share is not booked against any rule",
			returned: []any{ret("p1", "", 1, 1), ret("p3", "", 1, 3)},
			tax:      4,
			want:     map[string]float64{"vat": -1},
		},
		{
			name:     "returned quantity is capped at the sold quantity",
			returned: []any{ret("p1", "", 8, 8)},
			tax:      4,
			want:     map[string]float64{"vat": -4},
		},
		{
			name:     "rounding remainder lands on the last rule",
			returned: []any{ret("p4", "", 1, 0.33)},
			tax:      0.33,
			want:     map[string]float64{"vat": -0.33},
		},
		{
			name:     "no refunded tax books nothing",
			returned: []any{ret("p1", "", 1, 1)},
			tax:      0,
			want:     map[string]float64{},
		},
		{
			name:     "unknown product books nothing",
			returned: []any{ret("zzz", "", 1, 1)},
			tax:      1,
			want:     map[string]float64{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, err := returnTaxEntryLines(sale, tt.returned, nil, tt.tax, 2)
			if err != nil {
				t.Fatal(err)
			}
			got := taxLineAmounts(lines)
			if len(got) != len(tt.want) {
				t.Fatalf("lines = %v, want %v", got, tt.want)
			}
			for rule, amount := range tt.want {
				if math.Abs(got[rule]-amount) > 1e-9 {
					t.Fatalf("%s = %v, want %v (all %v)", rule, got[rule], amount, got)
				}
			}
		})
	}
}

func TestReturnTaxEntryLinesDoesNotOverbookRoundedRuleShares(t *testing.T) {
	sale := []any{map[string]any{
		"product_id": "p1", "quantity": 1.0, "tax_total": 1.0,
		"taxes": []any{
			map[string]any{"tax_rule_id": "vat", "tax_amount": 0.51},
			map[string]any{"tax_rule_id": "lux", "tax_amount": 0.50},
		},
	}}
	returned := []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0, "tax": 1.0}}
	lines, err := returnTaxEntryLines(sale, returned, nil, 1.0, 2)
	if err != nil {
		t.Fatal(err)
	}
	amounts := taxLineAmounts(lines)
	if len(amounts) != 2 || math.Abs(amounts["vat"]+amounts["lux"]+1) > 1e-9 {
		t.Fatalf("tax entries %v exceed the 1.00 return tax reversal", amounts)
	}
}

func TestReturnTaxEntryLinesNeverReversesAReversal(t *testing.T) {
	taxes := make([]any, 5)
	for i := range taxes {
		taxes[i] = map[string]any{"tax_rule_id": string(rune('a' + i)), "tax_amount": 0.01}
	}
	sale := []any{map[string]any{"product_id": "p1", "quantity": 1.0, "tax_total": 0.05, "taxes": taxes}}
	returned := []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0, "tax": 0.05}}
	lines, err := returnTaxEntryLines(sale, returned, nil, 0.03, 2)
	if err != nil {
		t.Fatal(err)
	}
	amounts := taxLineAmounts(lines)
	var total float64
	for rule, amount := range amounts {
		if amount > 0 {
			t.Fatalf("rule %s books positive tax on a return: %v", rule, amounts)
		}
		total += amount
	}
	if math.Abs(total+0.03) > 1e-9 {
		t.Fatalf("tax entries %v do not match the 0.03 return tax reversal", amounts)
	}
}

func TestReturnTaxEntryLinesParsesDatabaseJSONBytes(t *testing.T) {
	sale := []byte(`[{"product_id":"p1","quantity":1,"tax_total":1,"taxes":[{"tax_rule_id":"vat","tax_amount":1}]}]`)
	returned := []byte(`[{"product_id":"p1","quantity_returned":1,"tax":1}]`)
	lines, err := returnTaxEntryLines(sale, returned, nil, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	amounts := taxLineAmounts(lines)
	if len(amounts) != 1 || amounts["vat"] != -1 {
		t.Fatalf("database JSON bytes lost return tax attribution: %v", amounts)
	}
}

func TestPersistReturnTaxEntriesRejectsMalformedStoredAmounts(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		saleQty, returnQty       any
		returnTax, ruleTaxAmount any
		wantErr                  bool
	}{
		{name: "valid", saleQty: 1.0, returnQty: 1.0, returnTax: 1.0, ruleTaxAmount: 1.0},
		{name: "sale quantity", saleQty: "bad", returnQty: 1.0, returnTax: 1.0, ruleTaxAmount: 1.0, wantErr: true},
		{name: "return quantity", saleQty: 1.0, returnQty: "bad", returnTax: 1.0, ruleTaxAmount: 1.0, wantErr: true},
		{name: "return tax", saleQty: 1.0, returnQty: 1.0, returnTax: "bad", ruleTaxAmount: 1.0, wantErr: true},
		{name: "rule tax", saleQty: 1.0, returnQty: 1.0, returnTax: 1.0, ruleTaxAmount: "bad", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Sale", map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "currency": "USD",
				"items": []any{map[string]any{
					"product_id": "p1", "quantity": tc.saleQty, "tax_total": 1.0,
					"taxes": []any{map[string]any{"tax_rule_id": "vat", "tax_amount": tc.ruleTaxAmount}},
				}},
			})
			tax := &recordingTaxPort{}
			svc := &DefaultService{taxCalc: tax}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			ret := map[string]any{"id": "r1", "sale_id": "s1", "items": []any{map[string]any{
				"product_id": "p1", "quantity_returned": tc.returnQty, "tax": tc.returnTax,
			}}}
			err := svc.persistReturnTaxEntries(ctx, crud.NewCRUDPort(repo), "t1", "c1", ret, nil, 1)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v, wantErr=%v", err, tc.wantErr)
			}
			wantCalls := 1
			if tc.wantErr {
				wantCalls = 0
			}
			if got := len(tax.persisted); got != wantCalls {
				t.Fatalf("persisted %d tax entries, want %d", got, wantCalls)
			}
		})
	}
}

func TestPersistReturnTaxEntriesRequiresSourceSale(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	tax := &recordingTaxPort{}
	svc := &DefaultService{taxCalc: tax}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	ret := map[string]any{"id": "r1", "sale_id": "missing", "items": []any{map[string]any{
		"product_id": "p1", "quantity_returned": 1.0, "tax": 1.0,
	}}}
	if err := svc.persistReturnTaxEntries(ctx, crud.NewCRUDPort(repo), "t1", "c1", ret, nil, 1); err == nil {
		t.Fatal("taxed return accepted without its source sale")
	}
	if len(tax.persisted) != 0 {
		t.Fatalf("tax entries persisted without a sale: %v", tax.persisted)
	}
}

func TestVoidSale_VoidsSaleTaxEntries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		portErr error
		wantErr bool
	}{
		{name: "entries voided with the sale"},
		{name: "void fails when the entries cannot be voided", portErr: errors.New("db down"), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedTestSession(repo, "tenant-test", "company-test")
			repo.Seed("Sale", map[string]any{
				"id": "s1", "status": "completed", "tenant_id": "t1", "company_id": "c1",
				"total": 11.0, "payment_method": "cash", "session_id": "sess-open",
			})
			repo.Seed("CashierSession", map[string]any{"id": "sess-open", "tenant_id": "t1", "company_id": "c1", "status": "open"})
			tax := &recordingTaxPort{err: tc.portErr}
			svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
				r := pluginkit.NewServiceRegistry()
				registerTestLookupPorts(r, crud.NewCRUDPort(repo))
				r.Deregister(plugincaps.CapTaxCalculation)
				r.Register(plugincaps.CapTaxCalculation, tax)
				return r
			}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})

			_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1", Reason: "rung twice"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if len(tax.voided) != 1 || tax.voided[0].entityType != "sale" || tax.voided[0].entityID != "s1" || tax.voided[0].reason != "rung twice" {
				t.Fatalf("voided = %+v", tax.voided)
			}
		})
	}
}

// Tax entries are written inside the sale transaction: a failure fails the sale
// instead of surfacing as a warning on a committed sale.
func TestProcessSaleTransaction_PersistsTaxEntriesInTx(t *testing.T) {
	for _, tc := range []struct {
		name    string
		portErr error
		wantErr bool
	}{
		{name: "entries recorded with the sale"},
		{name: "entry failure fails the sale", portErr: errors.New("db down"), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			seedTestSession(mock, "tenant-test", "company-test")
			mock.Seed("Product", map[string]any{
				"id": "prod-tax", "tenant_id": "tenant-test", "company_id": "company-test",
				"name": "Taxable", "price": 100.0, "sku": "TX1", "allow_negative_stock": true, "track_inventory": false,
			})
			mock.Seed("Warehouse", map[string]any{
				"id": "wh-tax", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active",
			})
			mock.Seed("TaxRule", map[string]any{
				"id": "tr-10", "tenant_id": "tenant-test", "company_id": "company-test",
				"name": "VAT", "rate": 10.0, "status": "active",
			})
			crudPort := crud.NewCRUDPort(mock)
			tax := &recordingTaxPort{mockTaxPort: mockTaxPort{repo: crudPort}, err: tc.portErr}
			reg := salesTestRegistry(crudPort)
			reg.Register(plugincaps.CapTaxCalculation, tax)
			svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg, EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}), newMockSaleStore(mock))

			reg.Register(plugincaps.CapWorkflow, mockWorkflowPort{})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
			})

			req := taxSaleReq("sale-tax-entries", 10.0)
			res, err := svc.ProcessSaleTransaction(ctx, req)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && len(res.Warnings) != 0 {
				t.Fatalf("unexpected warnings %v", res.Warnings)
			}
			if len(tax.persisted) != 1 || tax.persisted[0].entityType != "sale" || tax.persisted[0].entityID != saleID("tenant-test", "company-test", req.IdempotencyKey) {
				t.Fatalf("persisted = %+v", tax.persisted)
			}
			if got := taxLineAmounts(tax.persisted[0].lines); math.Abs(got["tr-10"]-10) > 1e-9 {
				t.Fatalf("sale tax lines = %v, want tr-10 10", got)
			}
		})
	}
}

// A product sold on two lines under different tax rules and returned in two
// goes: the second return's tax goes to the second line's rule, the units the
// first return took back being gone from the first line.
func TestReturnTaxEntryLinesSkipsUnitsEarlierReturnsTookBack(t *testing.T) {
	sale := []any{
		map[string]any{"product_id": "p1", "quantity": 1.0, "tax_total": 1.4,
			"taxes": []any{map[string]any{"tax_rule_id": "vat14", "tax_amount": 1.4}}},
		map[string]any{"product_id": "p1", "quantity": 1.0, "tax_total": 0.5,
			"taxes": []any{map[string]any{"tax_rule_id": "vat5", "tax_amount": 0.5}}},
	}
	earlier := []any{[]any{map[string]any{"product_id": "p1", "quantity_returned": 1.0, "tax": 1.4}}}
	returned := []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0, "tax": 0.5}}
	lines, err := returnTaxEntryLines(sale, returned, earlier, 0.5, 2)
	if err != nil {
		t.Fatal(err)
	}
	amounts := taxLineAmounts(lines)
	if len(amounts) != 1 || math.Abs(amounts["vat5"]+0.5) > 1e-9 {
		t.Fatalf("second return's tax = %v, want all of it on vat5", amounts)
	}
}

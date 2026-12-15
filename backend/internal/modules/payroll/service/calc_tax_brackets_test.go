package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTaxBracketsFromRows(t *testing.T) {
	cases := []struct {
		name    string
		rows    []map[string]any
		want    []TaxBracket
		wantErr string
	}{
		{name: "empty", rows: nil, want: []TaxBracket{}},
		{
			name: "percent to fraction, sorted, open band last",
			rows: []map[string]any{
				{"name": "top", "rate": "25.0000", "up_to": nil},
				{"name": "b2", "rate": 10.0, "up_to": "30000.0000"},
				{"name": "b1", "rate": 0, "up_to": 15000},
			},
			want: []TaxBracket{{UpTo: 15000, Rate: 0}, {UpTo: 30000, Rate: 0.10}, {UpTo: math.MaxFloat64, Rate: 0.25}},
		},
		{name: "blank up_to is open", rows: []map[string]any{{"rate": 5, "up_to": ""}}, want: []TaxBracket{{UpTo: math.MaxFloat64, Rate: 0.05}}},
		{name: "rate above 100", rows: []map[string]any{{"name": "x", "rate": 120}}, wantErr: "invalid rate"},
		{name: "negative rate", rows: []map[string]any{{"name": "x", "rate": -1}}, wantErr: "invalid rate"},
		{name: "missing rate", rows: []map[string]any{{"name": "x", "up_to": 100}}, wantErr: "invalid rate"},
		{name: "non-numeric rate", rows: []map[string]any{{"name": "x", "rate": "abc"}}, wantErr: "invalid rate"},
		{name: "zero up_to", rows: []map[string]any{{"name": "x", "rate": 1, "up_to": 0}}, wantErr: "invalid upper bound"},
		{name: "non-numeric up_to", rows: []map[string]any{{"name": "x", "rate": 1, "up_to": "lots"}}, wantErr: "invalid upper bound"},
		{name: "two open bands", rows: []map[string]any{{"rate": 1}, {"rate": 2}}, wantErr: "no upper limit"},
		{name: "duplicate bound", rows: []map[string]any{{"rate": 1, "up_to": 10}, {"rate": 2, "up_to": 10.0}}, wantErr: "same upper bound"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := taxBracketsFromRows(tc.rows)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i].UpTo != tc.want[i].UpTo || math.Abs(got[i].Rate-tc.want[i].Rate) > 1e-12 {
					t.Fatalf("band %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestBuildPayrollPreviews_UsesCompanyBrackets(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active"}}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	company := []TaxBracket{{UpTo: 24000, Rate: 0}, {UpTo: math.MaxFloat64, Rate: 0.30}}
	cases := []struct {
		name   string
		inputs payrollInputs
		want   float64
	}{
		// 48,000/yr: 30% on 24,000 above the tax-free band = 7,200/yr.
		{name: "company brackets", inputs: payrollInputs{decimals: 2, taxBrackets: company}, want: 600},
		// Five bands: 4,350/yr.
		{name: "five bands", inputs: payrollInputs{decimals: 2, taxBrackets: testBrackets}, want: 362.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			previews, _ := mustPreviews(t, emps, nil, tc.inputs, period)
			if len(previews) != 1 || previews[0].Tax != tc.want {
				t.Fatalf("tax = %v, want %v", previews, tc.want)
			}
		})
	}
}

type bracketErrPort struct{ plugincaps.CRUDPort }

func (p bracketErrPort) List(ctx context.Context, entity string, f map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == payrollTaxBracketEntity {
		return nil, 0, errors.New("relation payroll_tax_brackets does not exist")
	}
	return p.CRUDPort.List(ctx, entity, f, limit, offset)
}

func TestHandlePayrollRunCreated_TaxBracketSource(t *testing.T) {
	cases := []struct {
		name       string
		brackets   []map[string]any
		failLoad   bool
		wantStatus string
		wantTax    float64
	}{
		// 3,000/month = 36,000/yr; company taxes everything at 20% = 600/month.
		{name: "company table", brackets: []map[string]any{{"id": "tb1", "name": "All", "rate": "20.0000", "up_to": nil, "is_active": true}}, wantStatus: "calculated", wantTax: 600},
		{name: "no table fails the run", wantStatus: "error"},
		{name: "no open top band fails the run", brackets: []map[string]any{{"id": "tb1", "name": "Low", "rate": 10.0, "up_to": 50000.0, "is_active": true}}, wantStatus: "error"},
		{name: "load error fails the run", failLoad: true, wantStatus: "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedTestCompanies(repo)
			repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 3000.0, "employment_status": "active"})
			for _, b := range tc.brackets {
				b["tenant_id"], b["company_id"] = "t1", "c1"
				repo.Seed(payrollTaxBracketEntity, b)
			}
			var port plugincaps.CRUDPort = crud.NewCRUDPort(repo)
			if tc.failLoad {
				port = bracketErrPort{port}
			}
			outbox := &payrollTestOutbox{}
			r := pluginkit.NewServiceRegistry()
			r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
			svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: r, TxMgr: testTxManager{}, Outbox: outbox}))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			res, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{CompanyID: "c1", PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30"})
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != tc.wantStatus {
				t.Fatalf("response status = %v, want %s", res.Status, tc.wantStatus)
			}
			run, slips := finishTestPayroll(t, ctx, svc, repo, outbox, res.PayrollRunID)
			if run["status"] != tc.wantStatus {
				t.Fatalf("run status = %v (notes %v), want %s", run["status"], run["notes"], tc.wantStatus)
			}
			if tc.wantStatus == "error" {
				if len(slips) != 0 || !strings.Contains(mapString(run, "notes"), "Tax brackets") {
					t.Fatalf("failed load must not pay: slips=%d notes=%v", len(slips), run["notes"])
				}
				return
			}
			if len(slips) != 1 || slips[0]["tax_amount"] != tc.wantTax {
				t.Fatalf("payslips = %v, want tax %v", slips, tc.wantTax)
			}
		})
	}
}

package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func reportsTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, mockLedgerLookup{repo: repo})
	reg.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(repo))
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg})
}

// mockLedgerLookup stands in for finance's ledger aggregate over the mock
// repository: the seeded TransactionLedger rows are the posted lines, summed
// per account within the date range (on transaction_date, as calendar days).
type mockLedgerLookup struct {
	plugincaps.FinanceLookupPort
	repo plugincaps.CRUDPort
}

// PostingAccounts is the posting profile of ledgerFixture's chart.
func (m mockLedgerLookup) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	return map[string]string{"sales_tax_payable": "vat_out", "input_tax": "vat_in", "cash": "cash"}, nil
}

func (m mockLedgerLookup) AggregateLedgers(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	rows, err := m.windowLines(ctx, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	byAccount := map[string]*plugincaps.FinanceLedgerAggregateRow{}
	var order []string
	for _, r := range rows {
		id := fmt.Sprint(r["account_id"])
		row, ok := byAccount[id]
		if !ok {
			name, _ := r["account_name"].(string)
			typ, _ := r["account_type"].(string)
			code, _ := r["account_code"].(string)
			subtype, _ := r["account_subtype"].(string)
			row = &plugincaps.FinanceLedgerAggregateRow{
				AccountID: id, AccountCode: code, AccountName: name, AccountType: typ, AccountSubtype: subtype,
			}
			byAccount[id] = row
			order = append(order, id)
		}
		if v, ok := r["debit"].(float64); ok {
			row.Debit += v
		}
		if v, ok := r["credit"].(float64); ok {
			row.Credit += v
		}
	}
	out := make([]plugincaps.FinanceLedgerAggregateRow, 0, len(order))
	for _, id := range order {
		out = append(out, *byAccount[id])
	}
	return out, nil
}

// AggregateLedgerSources sums the window's lines of accountIDs per account
// and the line's seeded "source".
func (m mockLedgerLookup) AggregateLedgerSources(ctx context.Context, tenantID, companyID, dateFrom, dateTo string, accountIDs []string) ([]plugincaps.FinanceLedgerSourceRow, error) {
	rows, err := m.windowLines(ctx, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	var out []plugincaps.FinanceLedgerSourceRow
	index := map[[2]string]int{}
	for _, r := range rows {
		id, source := fmt.Sprint(r["account_id"]), fmt.Sprint(r["source"])
		if !slices.Contains(accountIDs, id) {
			continue
		}
		i, ok := index[[2]string{id, source}]
		if !ok {
			i = len(out)
			index[[2]string{id, source}] = i
			out = append(out, plugincaps.FinanceLedgerSourceRow{AccountID: id, Source: source})
		}
		debit, _ := r["debit"].(float64)
		credit, _ := r["credit"].(float64)
		out[i].Debit += debit
		out[i].Credit += credit
	}
	return out, nil
}

// windowLines are the seeded TransactionLedger rows with an account dated in
// the window (on transaction_date, as calendar days).
func (m mockLedgerLookup) windowLines(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]map[string]any, error) {
	rows, err := m.repo.ListData(ctx, "TransactionLedger", map[string]any{"tenant_id": tenantID, "company_id": companyID}, 10000, 0)
	if err != nil {
		return nil, err
	}
	day := func(v any) string {
		s := fmt.Sprint(v)
		if t, ok := v.(time.Time); ok {
			s = t.UTC().Format(time.RFC3339)
		}
		if len(s) >= 10 {
			return s[:10]
		}
		return s
	}
	var out []map[string]any
	for _, r := range rows {
		if r["account_id"] == nil || fmt.Sprint(r["account_id"]) == "" {
			continue
		}
		if d := day(r["transaction_date"]); r["transaction_date"] != nil &&
			((dateFrom != "" && d < dateFrom[:10]) || (dateTo != "" && d > dateTo[:10])) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func reportsTestDepsWithRegistry(reg pluginkit.ServiceRegistry) pluginkit.ServiceDeps {
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return depstest.Complete(pluginkit.ServiceDeps{Registry: reg})
}

// ---------------------------------------------------------------------------
// Mock repository
// ---------------------------------------------------------------------------

type mockEntityRepo struct {
	data map[string]map[string]map[string]any
}

func newMockRepo() *mockEntityRepo {
	return &mockEntityRepo{data: map[string]map[string]map[string]any{}}
}

func (m *mockEntityRepo) seed(entity string, items ...map[string]any) {
	if m.data[entity] == nil {
		m.data[entity] = map[string]map[string]any{}
	}
	for _, item := range items {
		id, _ := item["id"].(string)
		cpy := make(map[string]any, len(item))
		for k, v := range item {
			cpy[k] = v
		}
		m.data[entity][id] = cpy
	}
}

func (m *mockEntityRepo) List(
	_ context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	bucket := m.data[entity]
	if bucket == nil {
		return []map[string]any{}, 0, nil
	}
	var items []map[string]any
	for _, v := range bucket {
		if matchesFilters(v, filters) && m.variantListed(entity, filters, v) {
			items = append(items, leanListRow(entity, filters, v))
		}
	}
	total := int64(len(items))
	start := int(offset)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(limit)
	if limit == 0 {
		end = len(items)
	}
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

// variantListed is the repository's variant rule: a variant of a deleted or
// archived product is listed only when the caller asks for those.
func (m *mockEntityRepo) variantListed(entity string, filters, row map[string]any) bool {
	if entity != "ProductVariant" || filters["include_archived_products"] == true {
		return true
	}
	product := m.data["Product"][fmt.Sprint(row["product_id"])]
	deleted, _ := product["deleted_at"].(string)
	archived, _ := product["archived"].(bool)
	return deleted == "" && !archived
}

// leanInvoiceColumns are the columns an Invoice list carries unless the caller
// names others in __fields (the entity repository's lean list projection).
var leanInvoiceColumns = []string{
	"id", "tenant_id", "company_id", "invoice_number", "customer_id", "customer_name",
	"status", "total", "due_at", "paid_at", "created_at", "updated_at", "amount_paid", "balance_due",
}

func leanListRow(entity string, filters, row map[string]any) map[string]any {
	if entity != "Invoice" {
		return row
	}
	fields, named := filters["__fields"].([]string)
	if named {
		fields = append([]string{"id", "tenant_id", "company_id"}, fields...)
	} else {
		fields = leanInvoiceColumns
	}
	out := make(map[string]any, len(fields))
	for _, k := range fields {
		if v, ok := row[k]; ok {
			out[k] = v
		}
	}
	return out
}

func (m *mockEntityRepo) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return m.List(ctx, entity, filters, limit, offset)
}

func (m *mockEntityRepo) ListWithCursor(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit int32,
	cursor string,
) ([]map[string]any, int64, int64, error) {
	items, _, err := m.List(ctx, entity, filters, 0, 0)
	if err != nil {
		return nil, 0, 0, err
	}
	sort.Slice(items, func(i, j int) bool { return fmt.Sprint(items[i]["id"]) < fmt.Sprint(items[j]["id"]) })
	start := sort.Search(len(items), func(i int) bool { return fmt.Sprint(items[i]["id"]) > cursor })
	items = items[start:]
	if len(items) > int(limit) {
		return items[:limit], 0, 1, nil
	}
	return items, 0, 0, nil
}

func (m *mockEntityRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return nil, apperr.NotFound(entity, "")
	}
	return m.data[entity][id], nil
}

func (m *mockEntityRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if m.data[entity] == nil {
		m.data[entity] = map[string]map[string]any{}
	}
	id, _ := payload["id"].(string)
	cpy := make(map[string]any, len(payload))
	for k, v := range payload {
		cpy[k] = v
	}
	m.data[entity][id] = cpy
	return cpy, nil
}

func (m *mockEntityRepo) Update(_ context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return nil, apperr.NotFound(entity, "")
	}
	for k, v := range payload {
		m.data[entity][id][k] = v
	}
	return m.data[entity][id], nil
}

func (m *mockEntityRepo) Delete(_ context.Context, entity, id string) (bool, error) {
	if m.data[entity] == nil {
		return false, nil
	}
	_, ok := m.data[entity][id]
	delete(m.data[entity], id)
	return ok, nil
}

func (m *mockEntityRepo) HardDelete(ctx context.Context, entity, id string) (bool, error) {
	return m.Delete(ctx, entity, id)
}

func (m *mockEntityRepo) Archive(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = true
	return row, nil
}

func (m *mockEntityRepo) Restore(_ context.Context, entity, id string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = false
	return row, nil
}

func (m *mockEntityRepo) Void(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["voided_at"] = time.Now().Format(time.RFC3339)
	return row, nil
}

func (m *mockEntityRepo) Search(
	_ context.Context,
	entity, query string,
	_ []string,
	limit int32,
) ([]map[string]any, error) {
	bucket := m.data[entity]
	var out []map[string]any
	q := strings.ToLower(query)
	for _, row := range bucket {
		if name, ok := row["name"].(string); ok && strings.Contains(strings.ToLower(name), q) {
			out = append(out, row)
		}
	}
	if limit > 0 && len(out) > int(limit) {
		out = out[:limit]
	}
	return out, nil
}

func (m *mockEntityRepo) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, entity, filters, limit, offset)
	return items, err
}

func (m *mockEntityRepo) Count(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	_, total, err := m.List(ctx, entity, filters, 0, 0)
	return total, err
}

func (m *mockEntityRepo) SearchPage(
	ctx context.Context,
	entity, query string,
	fields []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	all, err := m.Search(ctx, entity, query, fields, 0)
	if err != nil {
		return nil, 0, err
	}
	total := int64(len(all))
	start := int(offset)
	if start > len(all) {
		return nil, total, nil
	}
	end := start + int(limit)
	if limit <= 0 {
		end = len(all)
	} else if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

func (m *mockEntityRepo) SearchPageData(
	ctx context.Context,
	entity, query string,
	fields []string,
	limit, offset int32,
) ([]map[string]any, error) {
	items, _, err := m.SearchPage(ctx, entity, query, fields, limit, offset)
	return items, err
}

func (m *mockEntityRepo) SearchCount(ctx context.Context, entity, query string, fields []string) (int64, error) {
	all, err := m.Search(ctx, entity, query, fields, 0)
	if err != nil {
		return 0, err
	}
	return int64(len(all)), nil
}

func (m *mockEntityRepo) QueryEntityPage(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	items, total, err := m.List(ctx, entity, params.Filters, params.Limit, params.Offset)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	t := total
	return plugincaps.QueryPageResult{Items: items, Total: &t}, nil
}

func (m *mockEntityRepo) QueryEntityData(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) ([]map[string]any, error) {
	return m.ListData(ctx, entity, params.Filters, params.Limit, params.Offset)
}

func (m *mockEntityRepo) CountEntity(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (int64, error) {
	return m.Count(ctx, entity, params.Filters)
}

func (m *mockEntityRepo) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, entity, filters, int32(opts.Limit), int32(opts.Offset))
	return items, err
}

func (m *mockEntityRepo) Sum(_ context.Context, entity, column string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (m *mockEntityRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *mockEntityRepo) ResolveRegisterHome(_ context.Context, registerID string) (string, string, error) {
	for _, bucket := range m.data {
		if item, ok := bucket[registerID]; ok {
			tid, _ := item["tenant_id"].(string)
			cid, _ := item["company_id"].(string)
			if tid != "" && cid != "" {
				return tid, cid, nil
			}
		}
	}
	return "", "", errors.New("not found")
}

var _ plugincaps.CRUDPort = (*mockEntityRepo)(nil)

type reportsFinanceLookupStub struct {
	aggregateLedgersCalls int
	postingAccounts       map[string]string
}

func (r *reportsFinanceLookupStub) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	return r.postingAccounts, nil
}

func (r *reportsFinanceLookupStub) GetCurrency(_ context.Context, _ string) (map[string]any, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (r *reportsFinanceLookupStub) GetBaseCurrency(_ context.Context, _ string) (string, error) {
	return "", plugincaps.ErrCapabilityUnavailable
}
func (r *reportsFinanceLookupStub) GetInvoice(_ context.Context, _ string) (*plugincaps.FinanceInvoiceInfo, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (r *reportsFinanceLookupStub) CountInvoices(_ context.Context, _, _ string) (int64, error) {
	return 0, plugincaps.ErrCapabilityUnavailable
}
func (r *reportsFinanceLookupStub) ListCurrencies(_ context.Context, _ map[string]any, _ int) ([]map[string]any, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (r *reportsFinanceLookupStub) AggregateLedgers(
	_ context.Context,
	_, _, _, _ string,
) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	r.aggregateLedgersCalls++
	return []plugincaps.FinanceLedgerAggregateRow{{
		AccountID:   "acc-cash",
		AccountName: "Cash",
		Debit:       125.0,
		Credit:      0,
	}}, nil
}

func (r *reportsFinanceLookupStub) AggregateLedgersByCostCenter(context.Context, string, string, string, string) ([]plugincaps.FinanceCostCenterLedgerRow, error) {
	return nil, nil
}

func (r *reportsFinanceLookupStub) CostCenters(context.Context, string, string) ([]plugincaps.FinanceCostCenter, error) {
	return nil, nil
}

func (r *reportsFinanceLookupStub) AggregateLedgerSources(context.Context, string, string, string, string, []string) ([]plugincaps.FinanceLedgerSourceRow, error) {
	return nil, nil
}

func (r *reportsFinanceLookupStub) ExchangeRateOn(context.Context, string, string, string, string, time.Time) (float64, time.Time, bool, error) {
	return 0, time.Time{}, false, nil
}

func (r *reportsFinanceLookupStub) CollectionActivity(context.Context, string, string, []string) (map[string]plugincaps.CollectionActivity, error) {
	return nil, nil
}

func (r *reportsFinanceLookupStub) OpenItems(context.Context, string, string, string, time.Time) ([]plugincaps.FinanceOpenItem, error) {
	return nil, nil
}

var _ plugincaps.FinanceLookupPort = (*reportsFinanceLookupStub)(nil)

type reportsEntityRepoWithFinance struct {
	*mockEntityRepo
	finance financerepo.FinanceRepository
}

func (r *reportsEntityRepoWithFinance) FinanceRepository() financerepo.FinanceRepository {
	return r.finance
}

var _ plugincaps.CRUDPort = (*reportsEntityRepoWithFinance)(nil)

func matchesFilters(row, filters map[string]any) bool {
	// As the repository: a deleted row is listed only when the caller asks for deleted rows.
	if deleted, _ := row["deleted_at"].(string); deleted != "" && filters["include_deleted"] != true {
		return false
	}
	for k, v := range filters {
		if k == "__skip_total" || k == "include_total" || k == "include_archived" || k == "include_deleted" || k == "include_archived_products" || k == "__fields" {
			continue
		}
		if opMap, ok := v.(map[string]any); ok {
			rv, hasKey := row[k]
			if !hasKey {
				continue
			}
			rvStr := fmt.Sprintf("%v", rv)
			for op, opVal := range opMap {
				if op == "$in" {
					found := false
					switch list := opVal.(type) {
					case []string:
						for _, x := range list {
							found = found || x == rvStr
						}
					case []any:
						for _, x := range list {
							found = found || fmt.Sprintf("%v", x) == rvStr
						}
					}
					if !found {
						return false
					}
					continue
				}
				cmpStr := fmt.Sprintf("%v", opVal)
				switch op {
				case "$gte":
					if rvStr < cmpStr {
						return false
					}
				case "$lte":
					if rvStr > cmpStr {
						return false
					}
				case "$gt":
					if rvStr <= cmpStr {
						return false
					}
				case "$lt":
					if rvStr >= cmpStr {
						return false
					}
				}
			}
			continue
		}
		rv, ok := row[k]
		if !ok {
			// nil filter (e.g. deleted_at: nil) matches rows where the key is absent.
			if v == nil {
				continue
			}
			return false
		}
		if rv != v {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func defaultParams() types.ReportRequest {
	return types.ReportRequest{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
	}
}

func testCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
		UserID:    "u-1",
		Role:      "tenant_admin",
	})
}

func TestBuildScopeFilters_RejectsTenantMismatch(t *testing.T) {
	s := NewService(reportsTestDeps(newMockRepo()))
	svc := s.(*DefaultReportService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-a",
		CompanyID: "company-a",
		UserID:    "u-1",
		Role:      "admin",
	})

	_, _, err := svc.buildScopeFilters(ctx, types.ReportRequest{
		TenantID:  "tenant-b",
		CompanyID: "company-a",
	})
	if err == nil {
		t.Fatal("expected tenant mismatch error")
	}
	if !strings.Contains(err.Error(), "tenant_id mismatch with request scope") {
		t.Fatalf("expected tenant mismatch error, got %v", err)
	}
}

func TestBuildScopeFilters_PlatformAdminCanResolveFromParams(t *testing.T) {
	s := NewService(reportsTestDeps(newMockRepo()))
	svc := s.(*DefaultReportService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "platform-1",
		Role:   "platform_admin",
	})

	filters, _, err := svc.buildScopeFilters(ctx, types.ReportRequest{
		TenantID:  "tenant-p",
		CompanyID: "company-p",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := fmt.Sprintf("%v", filters["tenant_id"]); got != "tenant-p" {
		t.Fatalf("expected tenant_id filter tenant-p, got %v", got)
	}
	if got := fmt.Sprintf("%v", filters["company_id"]); got != "company-p" {
		t.Fatalf("expected company_id filter company-p, got %v", got)
	}
}

// The application builds every module before any registers its
// capabilities, so the reports service must find the finance, catalog and
// inventory lookups registered after it was built.
func TestNewService_ResolvesLookupsRegisteredAfterConstruction(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	repo := newMockRepo()
	svc := NewService(reportsTestDepsWithRegistry(reg))

	finance := &reportsFinanceLookupStub{}
	reg.Register(plugincaps.CapFinanceLookup, finance)
	reg.Register(plugincaps.CapInventoryLookup, fakeInventoryValuer{
		InventoryLookupPort: plugincaps.NewCRUDInventoryLookup(repo),
		valuation:           &plugincaps.InventoryValuation{Method: "fifo"},
	})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(repo))

	if _, err := svc.GetTrialBalance(testCtx(), defaultParams()); err != nil {
		t.Fatalf("trial balance: %v", err)
	}
	if finance.aggregateLedgersCalls != 1 {
		t.Fatalf("AggregateLedgers calls = %d, want 1", finance.aggregateLedgersCalls)
	}
	valuation, err := svc.GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("inventory valuation: %v", err)
	}
	if valuation.ValuationMethod != "fifo" {
		t.Fatalf("valuation method = %q, want the inventory engine's fifo", valuation.ValuationMethod)
	}
}

// ---------------------------------------------------------------------------
// GetTrialBalance
// ---------------------------------------------------------------------------

func TestGetTrialBalance_UsesFinanceLookup(t *testing.T) {
	finance := &reportsFinanceLookupStub{}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, finance)

	svc := NewService(reportsTestDepsWithRegistry(reg))
	result, err := svc.GetTrialBalance(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if finance.aggregateLedgersCalls != 1 {
		t.Fatalf("AggregateLedgers calls = %d, want 1", finance.aggregateLedgersCalls)
	}
	if result.TotalDebit != 125.0 || result.TotalCredit != 0 {
		t.Fatalf("unexpected totals: debit=%v credit=%v", result.TotalDebit, result.TotalCredit)
	}
}

func TestGetTrialBalance_WithTransactions(t *testing.T) {
	repo := newMockRepo()
	repo.seed(
		"TransactionLedger",
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_id": "acc-cash", "account_name": "Cash", "debit": 1000.0, "credit": 0.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_id": "acc-cash", "account_name": "Cash", "debit": 500.0, "credit": 0.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_id": "acc-revenue", "account_name": "Revenue", "debit": 0.0, "credit": 1500.0,
		})),
	)

	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetTrialBalance(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TotalDebit != 1500.0 {
		t.Errorf("expected total_debit=1500, got %v", result.TotalDebit)
	}
	if result.TotalCredit != 1500.0 {
		t.Errorf("expected total_credit=1500, got %v", result.TotalCredit)
	}
}

func TestGetTrialBalance_EmptyData(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetTrialBalance(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TotalDebit != 0 {
		t.Errorf("expected total_debit=0, got %v", result.TotalDebit)
	}
	if result.TotalCredit != 0 {
		t.Errorf("expected total_credit=0, got %v", result.TotalCredit)
	}
}

// ---------------------------------------------------------------------------
// GetBalanceSheet
// ---------------------------------------------------------------------------

func TestGetBalanceSheet_Totals(t *testing.T) {
	repo := newMockRepo()
	repo.seed(
		"TransactionLedger",
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "asset", "debit": 5000.0, "credit": 0.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "liability", "debit": 0.0, "credit": 2000.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "equity", "debit": 0.0, "credit": 3000.0,
		})),
	)

	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetBalanceSheet(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TotalAssets != 5000.0 {
		t.Errorf("expected assets=5000, got %v", result.TotalAssets)
	}
	if result.TotalLiabilities != 2000.0 {
		t.Errorf("expected liabilities=2000, got %v", result.TotalLiabilities)
	}
	if result.TotalEquity != 3000.0 {
		t.Errorf("expected equity=3000, got %v", result.TotalEquity)
	}
}

// ---------------------------------------------------------------------------
// GetProfitLoss
// ---------------------------------------------------------------------------

func TestGetProfitLoss_RevenueExpense(t *testing.T) {
	repo := newMockRepo()
	repo.seed(
		"TransactionLedger",
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "revenue", "debit": 0.0, "credit": 10000.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "expense", "debit": 4000.0, "credit": 0.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"account_type": "expense", "debit": 1500.0, "credit": 0.0,
		})),
	)

	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetProfitLoss(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TotalRevenue != 10000.0 {
		t.Errorf("expected revenue=10000, got %v", result.TotalRevenue)
	}
	if result.TotalExpenses != 5500.0 {
		t.Errorf("expected expenses=5500, got %v", result.TotalExpenses)
	}
	if result.NetProfit != 4500.0 {
		t.Errorf("expected net_profit=4500, got %v", result.NetProfit)
	}
}

// ---------------------------------------------------------------------------
// GetARAgingReport
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GetAPAgingReport
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GetInventoryValuation
// ---------------------------------------------------------------------------

func TestGetInventoryValuation_StockValuation(t *testing.T) {
	repo := newMockRepo()
	repo.seed(
		"StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{
			"product_id": "prod-1", "product_name": "Widget", "quantity_on_hand": 100.0,
		})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{
			"product_id": "prod-2", "product_name": "Gadget", "quantity_on_hand": 50.0,
		})),
	)
	repo.seed("Product",
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "prod-1", "cost_price": 5.0})),
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "prod-2", "cost_price": 20.0})),
	)

	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := 100.0*5.0 + 50.0*20.0
	if result.TotalValue != expected {
		t.Errorf("expected total_value=%v, got %v", expected, result.TotalValue)
	}
}

func TestGetInventoryValuation_FallbackToCostPrice(t *testing.T) {
	repo := newMockRepo()
	// No costing engine: the product cost_price values the stock.
	repo.seed(
		"StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{
			"product_id": "prod-fb", "product_name": "Fallback", "quantity_on_hand": 10.0,
		})),
	)
	repo.seed("Product", testutil.NewProduct(testutil.WithFields(map[string]any{
		"id": "prod-fb", "cost_price": 8.0,
	})))

	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TotalValue != 80.0 {
		t.Errorf("expected total_value=80 (fallback to product cost_price), got %v", result.TotalValue)
	}
}

// ---------------------------------------------------------------------------
// GetTransactionReport
// ---------------------------------------------------------------------------

func TestGetTransactionReport_DateFiltering(t *testing.T) {
	repo := newMockRepo()
	repo.seed("JournalEntry",
		map[string]any{"id": "j-jun", "tenant_id": "tenant-test", "company_id": "company-test", "status": "posted", "journal_date": "2024-06-15", "journal_type": "sale"},
		map[string]any{"id": "j-dec31", "tenant_id": "tenant-test", "company_id": "company-test", "status": "posted", "journal_date": "2024-12-31"},
		map[string]any{"id": "j-draft", "tenant_id": "tenant-test", "company_id": "company-test", "status": "draft", "journal_date": "2024-07-01"},
		map[string]any{"id": "j-2025", "tenant_id": "tenant-test", "company_id": "company-test", "status": "posted", "journal_date": "2025-01-01"},
	)
	repo.seed(
		"TransactionLedger",
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"journal_id": "j-jun", "account_id": "acc-1", "debit": 100.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"journal_id": "j-dec31", "account_id": "acc-2", "debit": 200.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"journal_id": "j-draft", "account_id": "acc-3", "debit": 300.0,
		})),
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"journal_id": "j-2025", "account_id": "acc-4", "debit": 400.0,
		})),
	)

	svc := NewService(reportsTestDeps(repo))
	req := types.ReportRequest{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
		DateFrom:  "2024-01-01",
		DateTo:    "2024-12-31",
	}
	result, err := svc.GetTransactionReport(testCtx(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.DateFrom != "2024-01-01" {
		t.Errorf("expected date_from=2024-01-01, got %v", result.DateFrom)
	}
	if result.DateTo != "2024-12-31" {
		t.Errorf("expected date_to=2024-12-31, got %v", result.DateTo)
	}
	// Posted journals only, and the to-date is inclusive.
	if result.Total != 2 {
		t.Errorf("expected total=2, got %v", result.Total)
	}
	for _, line := range result.Rows {
		if line["journal_id"] == "j-jun" && line["journal_type"] != "sale" {
			t.Errorf("line of j-jun: journal_type=%v, want sale", line["journal_type"])
		}
	}
}

func TestGetTransactionReport_EmptyData(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(reportsTestDeps(repo))
	result, err := svc.GetTransactionReport(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 0 {
		t.Errorf("expected total=0, got %v", result.Total)
	}
}

func TestListAll_MarksIncompleteWhenCapped(t *testing.T) {
	repo := newMockRepo()
	for i := 0; i < 3; i++ {
		repo.seed("Invoice", testutil.NewInvoice(testutil.WithFields(map[string]any{
			"id":             fmt.Sprintf("inv-%d", i),
			"payment_status": "unpaid",
			"total":          50.0,
			"amount_paid":    0.0,
			"due_at":         "2024-01-01",
		})))
	}
	prevMax := reportMaxRows
	reportMaxRows = 1
	t.Cleanup(func() { reportMaxRows = prevMax })
	svc := &DefaultReportService{repo: repo}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test"})
	_, incomplete, err := svc.listAll(ctx, "Invoice", map[string]any{"tenant_id": "tenant-test"})
	if err != nil {
		t.Fatalf("listAll: %v", err)
	}
	if !incomplete {
		t.Fatal("expected incomplete when row cap is reached")
	}
}

func (*reportsFinanceLookupStub) IntercompanyLedger(context.Context, string, string, string, string) ([]plugincaps.FinanceIntercompanyRow, error) {
	return nil, nil
}

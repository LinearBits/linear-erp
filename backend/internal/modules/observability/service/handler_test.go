package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	obstypes "github.com/LinearBits/linear-erp/internal/modules/observability/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type observabilityTestPool struct {
	queryFn    func(context.Context, string, ...any) (pgx.Rows, error)
	queryRowFn func(context.Context, string, ...any) pgx.Row
	beginTxFn  func(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

func (p *observabilityTestPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if p.queryFn == nil {
		return nil, errors.New("unexpected pool query")
	}
	return p.queryFn(ctx, sql, args...)
}

func (p *observabilityTestPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if p.queryRowFn == nil {
		return observabilityTestRow{err: errors.New("unexpected pool query row")}
	}
	return p.queryRowFn(ctx, sql, args...)
}

func (p *observabilityTestPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected pool exec")
}

func (p *observabilityTestPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.BeginTx(ctx, pgx.TxOptions{})
}

func (p *observabilityTestPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	if p.beginTxFn == nil {
		return nil, errors.New("unexpected transaction")
	}
	return p.beginTxFn(ctx, opts)
}

type observabilityTestRow struct {
	err   error
	count int64
}

func (r observabilityTestRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*int64) = r.count
	return nil
}

type observabilityTestRows struct {
	columns []string
	rows    [][]any
	index   int
	err     error
}

func (r *observabilityTestRows) Close() {}

func (r *observabilityTestRows) Err() error { return r.err }

func (r *observabilityTestRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }

func (r *observabilityTestRows) FieldDescriptions() []pgconn.FieldDescription {
	descriptions := make([]pgconn.FieldDescription, len(r.columns))
	for i, column := range r.columns {
		descriptions[i] = pgconn.FieldDescription{Name: column}
	}
	return descriptions
}

func (r *observabilityTestRows) Next() bool {
	if r.index >= len(r.rows) {
		return false
	}
	r.index++
	return true
}

func (r *observabilityTestRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.rows) {
		return errors.New("no current row")
	}
	row := r.rows[r.index-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan destination count %d does not match column count %d", len(dest), len(row))
	}
	for i, value := range row {
		switch target := dest[i].(type) {
		case *string:
			stringValue, ok := value.(string)
			if !ok {
				return fmt.Errorf("column %d is not a string", i)
			}
			*target = stringValue
		case *float64:
			floatValue, ok := value.(float64)
			if !ok {
				return fmt.Errorf("column %d is not a float64", i)
			}
			*target = floatValue
		case *int64:
			intValue, ok := value.(int64)
			if !ok {
				return fmt.Errorf("column %d is not an int64", i)
			}
			*target = intValue
		default:
			return fmt.Errorf("unsupported scan destination %T", target)
		}
	}
	return nil
}

func (r *observabilityTestRows) Values() ([]any, error) {
	if r.index == 0 || r.index > len(r.rows) {
		return nil, errors.New("no current row")
	}
	return r.rows[r.index-1], nil
}

func (r *observabilityTestRows) RawValues() [][]byte { return nil }

func (r *observabilityTestRows) Conn() *pgx.Conn      { return nil }
func (r *observabilityTestRows) TypeMap() *pgtype.Map { return pgtype.NewMap() }

func TestHandleIndexSuggestionsScansProjectedColumns(t *testing.T) {
	pool := &observabilityTestPool{
		queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if !strings.Contains(sql, "pg_constraint") || !strings.Contains(sql, "contype = 'f'") {
				return nil, errors.New("expected index suggestions to inspect unindexed foreign keys")
			}
			return &observabilityTestRows{
				columns: []string{"table_name", "columns", "seq_scan", "idx_scan", "constraint_name"},
				rows:    [][]any{{"orders", "customer_id", int64(1250), int64(0), "orders_customer_id_fkey"}},
			}, nil
		},
	}
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
	request := httptest.NewRequest(http.MethodGet, "/index-suggestions", nil)
	response := httptest.NewRecorder()

	handler.handleIndexSuggestions(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Data []obstypes.IndexSuggestion `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	suggestions := body.Data
	if len(suggestions) != 1 || suggestions[0].TableName != "orders" || suggestions[0].Columns != "customer_id" {
		t.Fatalf("unexpected suggestions: %#v", suggestions)
	}
	if !strings.Contains(suggestions[0].Reason, "orders_customer_id_fkey") || suggestions[0].EstGain != "high" {
		t.Fatalf("unexpected suggestion metadata: %#v", suggestions[0])
	}
}

func TestHandleIndexSuggestionsDoesNotHideScanMismatch(t *testing.T) {
	pool := &observabilityTestPool{
		queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
			return &observabilityTestRows{
				columns: []string{"table_name", "duplicate_table_name", "columns", "seq_scan", "idx_scan"},
				rows:    [][]any{{"orders", "orders", "tenant_id", int64(725), int64(0)}},
			}, nil
		},
	}
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
	request := httptest.NewRequest(http.MethodGet, "/index-suggestions", nil)
	response := httptest.NewRecorder()

	handler.handleIndexSuggestions(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500 for scan mismatch, got %d: %s", response.Code, response.Body.String())
	}
}

// tenant_admin's "*" wildcard satisfies system:view; cluster-wide stats must
// still be refused to anyone but a platform operator.
func TestRoutesRejectTenantAdmin(t *testing.T) {
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: &observabilityTestPool{}}))
	for _, path := range []string{"/query-performance", "/query-insights", "/index-suggestions"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request = request.WithContext(tenant.WithScope(request.Context(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"}))
		response := httptest.NewRecorder()
		handler.Routes().ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s: expected 403 for tenant_admin, got %d", path, response.Code)
		}
	}
}

func TestHandleQueryInsightsReportsFailedQueries(t *testing.T) {
	pool := &observabilityTestPool{
		queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
			return nil, errors.New("permission denied for pg_stat_user_tables")
		},
	}
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
	response := httptest.NewRecorder()
	handler.handleQueryInsights(response, httptest.NewRequest(http.MethodGet, "/query-insights", nil))

	var body struct {
		Data obstypes.QueryInsightsResponse `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data.Warnings) == 0 {
		t.Fatalf("expected a warning when insight queries fail, got %s", response.Body.String())
	}
}

func TestHandleQueryInsightsDoesNotPrescribeAnUntargetedIndex(t *testing.T) {
	pool := &observabilityTestPool{
		queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if strings.Contains(sql, "n_dead_tup") {
				return &observabilityTestRows{columns: []string{"relname", "n_dead_tup", "n_live_tup"}}, nil
			}
			return &observabilityTestRows{
				columns: []string{"relname", "seq_scan", "idx_scan"},
				rows:    [][]any{{"user_roles", int64(37636), int64(574)}},
			}, nil
		},
	}
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
	response := httptest.NewRecorder()
	handler.handleQueryInsights(response, httptest.NewRequest(http.MethodGet, "/query-insights", nil))

	var body struct {
		Data obstypes.QueryInsightsResponse `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data.Insights) != 1 {
		t.Fatalf("expected one scan insight, got %#v", body.Data.Insights)
	}
	insight := body.Data.Insights[0]
	if !strings.Contains(insight.Description, "do not identify which queries ran") {
		t.Fatalf("expected a qualified table-level description, got %#v", insight)
	}
	if !strings.Contains(insight.Remediation, "EXPLAIN plans") || strings.Contains(insight.Remediation, "CREATE INDEX") {
		t.Fatalf("expected query-specific remediation, got %#v", insight)
	}
}

func TestHandleQueryPerformanceTotalsEveryPage(t *testing.T) {
	pool := &observabilityTestPool{
		queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
			if !strings.Contains(sql, "count(*)") || !strings.Contains(sql, "pg_stat_statements") {
				return observabilityTestRow{err: fmt.Errorf("unexpected query row %q", sql)}
			}
			return observabilityTestRow{count: 7}
		},
		queryFn: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
			if len(args) != 2 || args[0] != 3 || args[1] != 0 {
				return nil, fmt.Errorf("unexpected page args %v", args)
			}
			return &observabilityTestRows{
				columns: []string{"query", "avg_ms", "calls", "total_ms"},
				rows: [][]any{
					{"select 1", 9.0, int64(1), 9.0}, {"select 2", 8.0, int64(1), 8.0}, {"select 3", 7.0, int64(1), 7.0},
				},
			}, nil
		},
	}
	handler := NewObservabilityHandler(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
	response := httptest.NewRecorder()

	handler.handleQueryPerformance(response, httptest.NewRequest(http.MethodGet, "/query-performance?page_size=2", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Data obstypes.QueryPerformanceResponse `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := body.Data; got.Total != 7 || !got.HasMore || len(got.Data) != 2 {
		t.Fatalf("first page = total %d has_more %v rows %d; want 7, true, 2",
			got.Total, got.HasMore, len(got.Data))
	}
}

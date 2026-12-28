package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueryEngine_BuildQuery(t *testing.T) {
	repo := repository.NewPostgresEntityRepository(nil)
	engine := repository.NewQueryEngine(repo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	// Since plugins are not bootstrapped in this test, we must register the entity
	// policy manually so the query engine knows it is archivable and tenant scoped.
	entitypolicy.Register("ProductVariant", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		Archivable:    true,
		SoftDeletable: true,
	})

	_, _, err := engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10, Offset: 0},
		map[string]any{},
		nil,
		nil,
	)
	require.ErrorContains(t, err, "analytical query requires at least one group_by or aggregation")

	aggs := []plugincaps.AggregationOption{
		{Field: "price", Type: "sum", Alias: "total_price"},
	}
	groups := []plugincaps.GroupOption{
		{Field: "product_id"},
	}

	sql, args, err := engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 20, Offset: 5},
		map[string]any{"status": "active"},
		groups,
		aggs,
	)
	require.NoError(t, err)
	assert.Contains(
		t,
		sql,
		`SELECT product_id AS product_id, SUM(price) AS total_price FROM "product_variants" WHERE deleted_at IS NULL AND archived = $1 AND company_id = $2 AND status = $3 AND tenant_id = $4`,
	)
	assert.Contains(t, sql, "GROUP BY product_id")
	assert.Contains(t, sql, "LIMIT 20 OFFSET 5")
	assert.Len(t, args, 4)
	_, _, err = engine.BuildQuery(ctx, "ProductVariant", plugincaps.Pagination{Limit: 20, Offset: 100001},
		map[string]any{"status": "active"}, groups, aggs)
	require.ErrorContains(t, err, "offset exceeds 100000")
}

func TestQueryEngine_BuildQueryRejectsUnknownAnalyticalColumns(t *testing.T) {
	repo := repository.NewPostgresEntityRepository(&queryEngineColumnPool{
		columns: map[string][]string{
			"product_variants": {"id", "tenant_id", "company_id", "product_id", "price"},
		},
	})
	engine := repository.NewQueryEngine(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	entitypolicy.Register("ProductVariant", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	_, _, err := engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		[]plugincaps.GroupOption{{Field: "missing_column"}},
		nil,
	)
	require.ErrorContains(t, err, "unknown group by column")

	_, _, err = engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		nil,
		[]plugincaps.AggregationOption{{Field: "missing_column", Type: "sum"}},
	)
	require.ErrorContains(t, err, "unknown aggregation column")

	_, _, err = engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		[]plugincaps.GroupOption{{Field: "product_id"}},
		[]plugincaps.AggregationOption{{Field: "price", Type: "sum"}},
	)
	require.NoError(t, err)
}

func TestQueryEngine_BuildQueryAnalyticalSafetyGuards(t *testing.T) {
	repo := repository.NewPostgresEntityRepository(nil)
	engine := repository.NewQueryEngine(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	entitypolicy.Register("ProductVariant", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	sql, _, err := engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{},
		map[string]any{},
		[]plugincaps.GroupOption{{Field: "created_at", DateGrouping: "month"}},
		[]plugincaps.AggregationOption{{Type: "count", Field: "*"}},
	)
	require.NoError(t, err)
	assert.Contains(t, sql, "DATE_TRUNC('month', created_at) AS created_at")
	assert.Contains(t, sql, "COUNT(*) AS count_all")
	assert.Contains(t, sql, "GROUP BY DATE_TRUNC('month', created_at)")
	assert.Contains(t, sql, "ORDER BY DATE_TRUNC('month', created_at)")
	assert.Contains(t, sql, "LIMIT 50 OFFSET 0")

	_, _, err = engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		nil,
		[]plugincaps.AggregationOption{{Type: "median", Field: "price"}},
	)
	require.ErrorContains(t, err, "unsupported aggregation function")

	_, _, err = engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		[]plugincaps.GroupOption{{Field: "created_at", DateGrouping: "hour"}},
		nil,
	)
	require.ErrorContains(t, err, "unsupported date grouping")

	_, _, err = engine.BuildQuery(
		ctx,
		"ProductVariant",
		plugincaps.Pagination{Limit: 10},
		map[string]any{},
		nil,
		[]plugincaps.AggregationOption{{Type: "count", Field: "*", Alias: "count;drop"}},
	)
	require.ErrorContains(t, err, "invalid aggregation alias")
}

type queryEngineColumnPool struct {
	columns map[string][]string
}

func (p *queryEngineColumnPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "information_schema.columns") || len(args) != 1 {
		return nil, errors.New("unexpected Query")
	}
	table, _ := args[0].(string)
	return &queryEngineColumnRows{names: p.columns[table]}, nil
}

func (p *queryEngineColumnPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return &queryEngineColumnRows{err: errors.New("unexpected QueryRow")}
}

func (p *queryEngineColumnPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (p *queryEngineColumnPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *queryEngineColumnPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

type queryEngineColumnRows struct {
	pgx.Rows
	names []string
	index int
	err   error
}

func (r *queryEngineColumnRows) Close()     {}
func (r *queryEngineColumnRows) Err() error { return r.err }
func (r *queryEngineColumnRows) Next() bool {
	if r.index == len(r.names) {
		return false
	}
	r.index++
	return true
}
func (r *queryEngineColumnRows) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 1 || r.index == 0 {
		return errors.New("unexpected column scan")
	}
	name, ok := dest[0].(*string)
	if !ok {
		return errors.New("unexpected column scan destination")
	}
	*name = r.names[r.index-1]
	return nil
}

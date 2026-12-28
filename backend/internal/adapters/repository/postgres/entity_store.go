package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EntityScopePolicy describes the tenant/company columns enforced by a table.
type EntityScopePolicy struct {
	TenantScoped  bool
	CompanyScoped bool
}

// EntityScopeBehavior extends scope policy with behavior needed for ID predicates.
type EntityScopeBehavior struct {
	TenantScoped           bool
	CompanyScoped          bool
	Global                 bool
	IncludesNullTenantRows bool
	Archivable             bool
	SoftDeletable          bool
}

// IDScopeWhereOptions controls optional predicates appended to ID-scoped WHERE clauses.
type IDScopeWhereOptions struct {
	SkipSoftDeleteGuard      bool
	IncludeArchivedOrDeleted bool
	IncludeGlobalRows        bool
	// OwnerColumn/OwnerID pin a tenant-less setup_admin Get/Update/Delete to
	// its own bootstrap rows (same owner map as list filters).
	OwnerColumn string
	OwnerID     string
}

// EntityListOptions configures shared row_to_json list/count queries.
type EntityListOptions struct {
	WhereSQL     string
	Args         []any
	Columns      []string
	OrderBy      string
	Limit        int
	Offset       int
	IncludeTotal bool
	ForUpdate    bool
	// KeepsKeys locks without waiting for rows that reference the locked ones.
	KeepsKeys      bool
	InitialCapHint int
}

// EntityStore centralizes table-scoped list/count/soft-delete SQL.
//
// WS9 status: list/scope/soft-delete plus create/update payload column-drop
// and scope-inject helpers are shared by BaseRepository[T] and
// PostgresEntityRepository; typed and map adapters keep their own SQL assembly.
type EntityStore struct {
	db     db.Pool
	table  string
	policy EntityScopePolicy
}

func NewEntityStore(pool db.Pool, table string, policy EntityScopePolicy) *EntityStore {
	return &EntityStore{db: pool, table: table, policy: policy}
}

func (s *EntityStore) ReadQueryCtx(ctx context.Context) context.Context {
	return db.ReadCtxForPool(ctx, s.db)
}

func (s *EntityStore) Querier(ctx context.Context) db.DBTX {
	return Querier(ctx, s.db)
}

func (s *EntityStore) RequiresTenantScope() bool {
	return s.policy.TenantScoped
}

func (s *EntityStore) RequiresCompanyScope() bool {
	return s.policy.CompanyScoped
}

func (s *EntityStore) ResolveScope(ctx context.Context, tenantID, companyID *string) error {
	scope := tenant.FromContext(ctx)

	effectiveTenantID := strings.TrimSpace(*tenantID)
	if scope.TenantID != "" {
		if effectiveTenantID != "" && effectiveTenantID != scope.TenantID {
			return fmt.Errorf("tenant scope mismatch: expected %s, got %s", scope.TenantID, effectiveTenantID)
		}
		effectiveTenantID = scope.TenantID
	}

	effectiveCompanyID := strings.TrimSpace(*companyID)
	if scope.CompanyID != "" {
		if effectiveCompanyID != "" && effectiveCompanyID != scope.CompanyID {
			return fmt.Errorf("company scope mismatch: expected %s, got %s", scope.CompanyID, effectiveCompanyID)
		}
		effectiveCompanyID = scope.CompanyID
	}

	if s.RequiresTenantScope() && effectiveTenantID == "" {
		return errMissingTenantScope
	}
	if s.RequiresCompanyScope() && effectiveCompanyID == "" {
		return errMissingCompanyScope
	}

	*tenantID = effectiveTenantID
	*companyID = effectiveCompanyID
	return nil
}

func (s *EntityStore) BuildListWhere(
	ctx context.Context,
	tenantID, companyID string,
	filters []store.FilterOption,
) (string, []any, error) {
	if err := s.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return "", nil, err
	}
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if tenantID != "" {
		args = append(args, tenantID)
		where = append(where, fmt.Sprintf("tenant_id = $%d", len(args)))
	}
	if companyID != "" && s.RequiresCompanyScope() {
		args = append(args, companyID)
		where = append(where, fmt.Sprintf("company_id = $%d", len(args)))
	}
	where, args = appendSafeFilterClauses(where, args, filters)
	return strings.Join(where, " AND "), args, nil
}

func ListTyped[T any](
	s *EntityStore,
	ctx context.Context,
	tenantID, companyID string,
	options store.QueryOptions,
) (store.ListResult[T], error) {
	where, args, err := s.BuildListWhere(ctx, tenantID, companyID, options.Filters)
	if err != nil {
		return store.ListResult[T]{}, err
	}
	items, total, err := ScanListJSON[T](ctx, s.Querier(ctx), ListJSONOpts{
		Table:    s.table,
		WhereSQL: where,
		Args:     args,
		Limit:    int(options.Pagination.Limit),
		Offset:   int(options.Pagination.Offset),
	})
	if err != nil {
		return store.ListResult[T]{}, err
	}
	return store.ListResult[T]{Items: items, Total: total}, nil
}

func ListDataTyped[T any](
	s *EntityStore,
	ctx context.Context,
	tenantID, companyID string,
	options store.QueryOptions,
) ([]T, error) {
	where, args, err := s.BuildListWhere(ctx, tenantID, companyID, options.Filters)
	if err != nil {
		return nil, err
	}
	raw, _, err := s.ListJSON(ctx, EntityListOptions{
		WhereSQL:     where,
		Args:         args,
		Limit:        int(options.Pagination.Limit),
		Offset:       int(options.Pagination.Offset),
		IncludeTotal: false,
	})
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(raw))
	for _, row := range raw {
		var item T
		if err := json.Unmarshal(row, &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *EntityStore) Count(ctx context.Context, tenantID, companyID string, filters []store.FilterOption) (int64, error) {
	where, args, err := s.BuildListWhere(ctx, tenantID, companyID, filters)
	if err != nil {
		return 0, err
	}
	return s.CountWhere(ctx, where, args)
}

func (s *EntityStore) CountWhere(ctx context.Context, whereSQL string, args []any) (int64, error) {
	var total int64
	where := normalizeWhereClause(whereSQL)
	if err := s.Querier(ctx).QueryRow(ctx, "SELECT count(*) FROM "+s.table+" "+where, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

// ListSQL is the statement ListJSON runs with opts.Args.
func (s *EntityStore) ListSQL(opts EntityListOptions) (string, error) {
	where := normalizeWhereClause(opts.WhereSQL)
	if where == "" {
		return "", fmt.Errorf("where clause is required")
	}
	orderBy := strings.TrimSpace(opts.OrderBy)
	if orderBy == "" {
		orderBy = "created_at DESC NULLS LAST, id"
	} else if err := validateOrderBy(orderBy); err != nil {
		return "", err
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}
	tbl, err := pgkit.QuoteTableRef(s.table)
	if err != nil {
		return "", err
	}
	whereFrag := pgkit.LiteralSQL(where)
	orderFrag := pgkit.LiteralSQL(orderBy)
	// PERF: written into the statement, not bound. A generic plan takes a bound
	// limit for a tenth of the rows, and then walks the whole primary key to
	// find the few rows of a selective filter.
	limitFrag := pgkit.LiteralSQL(strconv.Itoa(limit))
	offsetFrag := pgkit.LiteralSQL(strconv.Itoa(offset))
	var sql string
	colList := strings.TrimSpace(strings.Join(opts.Columns, ", "))
	if colList == "" {
		if opts.IncludeTotal {
			sql = pgkit.FormatSQL(
				`SELECT row_to_json(t), (SELECT count(*) FROM %s %s) FROM %s t %s ORDER BY %s LIMIT %s OFFSET %s`,
				tbl, whereFrag, tbl, whereFrag, orderFrag, limitFrag, offsetFrag,
			).SQL()
		} else {
			sql = pgkit.FormatSQL(
				`SELECT row_to_json(t) FROM %s t %s ORDER BY %s LIMIT %s OFFSET %s`,
				tbl, whereFrag, orderFrag, limitFrag, offsetFrag,
			).SQL()
		}
	} else {
		lock := pgkit.LiteralSQL("")
		if opts.ForUpdate {
			lock = pgkit.LiteralSQL(" FOR UPDATE")
			if opts.KeepsKeys {
				lock = pgkit.LiteralSQL(" FOR NO KEY UPDATE")
			}
		}
		colFrag := pgkit.LiteralSQL(colList)
		if opts.IncludeTotal {
			sql = pgkit.FormatSQL(
				`SELECT row_to_json(t), (SELECT count(*) FROM %s %s) FROM (SELECT %s FROM %s %s ORDER BY %s LIMIT %s OFFSET %s%s) t`,
				tbl, whereFrag, colFrag, tbl, whereFrag, orderFrag, limitFrag, offsetFrag, lock,
			).SQL()
		} else {
			sql = pgkit.FormatSQL(
				`SELECT row_to_json(t) FROM (SELECT %s FROM %s %s ORDER BY %s LIMIT %s OFFSET %s%s) t`,
				colFrag, tbl, whereFrag, orderFrag, limitFrag, offsetFrag, lock,
			).SQL()
		}
	}

	return sql, nil
}

func (s *EntityStore) ListJSON(ctx context.Context, opts EntityListOptions) ([]json.RawMessage, int64, error) {
	sql, err := s.ListSQL(opts)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.Querier(ctx).Query(ctx, sql, opts.Args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	if opts.IncludeTotal {
		raw, total, err := scanJSONRowsWithTotal(rows)
		if err != nil {
			return nil, 0, err
		}
		if len(raw) == 0 && opts.Offset > 0 {
			total, err = s.CountWhere(ctx, opts.WhereSQL, opts.Args)
			if err != nil {
				return nil, 0, err
			}
		}
		return raw, total, nil
	}
	return scanJSONRows(rows, opts.InitialCapHint)
}

func (s *EntityStore) SoftDelete(ctx context.Context, tenantID, companyID, id string) (int64, error) {
	if err := s.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	id, err := entityid.ValidateParam("id", id)
	if err != nil {
		return 0, err
	}
	where := "id = $1"
	args := []any{id}
	if pinsTenant(s.table, s.RequiresTenantScope(), tenantID) {
		args = append(args, tenantID)
		where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
	}
	if s.RequiresCompanyScope() {
		args = append(args, companyID)
		where += fmt.Sprintf(" AND company_id = $%d", len(args))
	}
	return s.SoftDeleteWhere(ctx, where, args)
}

func (s *EntityStore) SoftDeleteWhere(ctx context.Context, whereSQL string, args []any) (int64, error) {
	tbl, err := pgkit.QuoteTableRef(s.table)
	if err != nil {
		return 0, err
	}
	q := pgkit.FormatSQL("UPDATE %s SET deleted_at = NOW(), updated_at = NOW() WHERE %s", tbl, pgkit.LiteralSQL(whereSQL))
	tag, err := s.Querier(ctx).Exec(ctx, q.SQL(), args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *EntityStore) HardDeleteWhere(ctx context.Context, whereSQL string, args []any) (int64, error) {
	tbl, err := pgkit.QuoteTableRef(s.table)
	if err != nil {
		return 0, err
	}
	q := pgkit.FormatSQL("DELETE FROM %s WHERE %s", tbl, pgkit.LiteralSQL(whereSQL))
	tag, err := s.Querier(ctx).Exec(ctx, q.SQL(), args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// enforceFetchedRowMatchesScope is defense-in-depth: ensure the fetched row aligns with the
// request scope after tenant/company predicates (catches regressions where scope is partially missing).
func enforceFetchedRowMatchesScope(entityKey string, row map[string]any, scope tenant.Scope) error {
	if row == nil {
		return apperr.Internal("scope check: missing entity row", errors.New("nil row"))
	}
	id := strings.TrimSpace(asString(row["id"]))
	rowTenant := strings.TrimSpace(asString(row["tenant_id"]))
	behavior := entitypolicy.GetBehavior(entityKey)
	if scope.TenantID != "" && behavior.TenantScoped && !entitypolicy.IncludesNullTenantRows(entityKey) {
		if rowTenant != scope.TenantID {
			return apperr.NotFound(entityKey, id)
		}
	}
	rowCompany := strings.TrimSpace(asString(row["company_id"]))
	if behavior.CompanyScoped &&
		strings.TrimSpace(scope.CompanyID) != "" &&
		!scope.IsSuperAdmin() && !scope.IsSetupAdmin() {
		if rowCompany != "" && rowCompany != scope.CompanyID {
			return apperr.NotFound(entityKey, id)
		}
	}
	return nil
}

// prepareGet is the statement Get reads a row with.
func (r *PostgresEntityRepository) prepareGet(ctx context.Context, entity, id string) (string, []any, error) {
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	// Get is a read: use the same read-scope rules as List. Write-scope here
	// blocked platform_admin global reads and other read-only callers.
	if err := validateReadScope(entityKey, scope); err != nil {
		return "", nil, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return "", nil, err
	}
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{IncludeGlobalRows: true, Read: true})
	if err != nil {
		return "", nil, err
	}
	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return "", nil, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return "", nil, err
	}
	sql := pgkit.FormatSQL(
		"SELECT row_to_json(t) FROM (SELECT %s FROM %s WHERE %s) t",
		pgkit.LiteralSQL(strings.Join(cols, ", ")),
		tbl,
		pgkit.LiteralSQL(where),
	).SQL()
	return sql, args, nil
}

// gotRow is Get's answer from the row its statement returned.
func gotRow(ctx context.Context, entity, id string, row pgx.Row) (map[string]any, error) {
	entityKey := normalizeEntityKey(entity)
	out, err := scanSingleRowJSON(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound(entity, id)
		}
		logEntityAttrFailure(ctx, "db.entity.get.failed", "repository.PostgresEntityRepository.Get", "query", "entity", entityKey, err)
		return nil, err
	}
	if err := enforceFetchedRowMatchesScope(entityKey, out, tenant.FromContext(ctx)); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *PostgresEntityRepository) Get(ctx context.Context, entity string, id string) (map[string]any, error) {
	defer TrackQuery(ctx, "Get", entity, time.Now(), "postgres_entity_repository_crud.Get")()
	qCtx, cancel := withListQueryTimeout(ctx)
	defer cancel()
	ctx = r.readCtx(qCtx)

	sql, args, err := r.prepareGet(ctx, entity, id)
	if err != nil {
		return nil, err
	}
	return gotRow(ctx, entity, id, r.querier(ctx).QueryRow(ctx, sql, args...))
}

// entityWrite is a create or update, checked and ready to run.
type entityWrite struct {
	entity    string
	entityKey string
	table     string
	// id and columns are the row and columns an update sets.
	id      string
	columns []string
	sql     string
	args    []any
	// version is the row version an update expects.
	version any
}

func (r *PostgresEntityRepository) Create(
	ctx context.Context,
	entity string,
	payload map[string]any,
) (map[string]any, error) {
	defer TrackQuery(ctx, "Create", entity, time.Now(), "postgres_entity_repository_crud.Create")()

	w, err := r.prepareCreate(ctx, entity, payload)
	if err != nil {
		return nil, err
	}
	return r.guardedWrite(ctx, w.table, func(ctx context.Context) (map[string]any, error) {
		var raw []byte
		if err := r.querier(ctx).QueryRow(ctx, w.sql, w.args...).Scan(&raw); err != nil {
			return nil, w.createError(ctx, err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			logEntityAttrFailure(ctx, "db.entity.create.unmarshal_failed", "repository.PostgresEntityRepository.Create", "unmarshal", "entity", w.entityKey, err)
			return nil, err
		}
		return out, nil
	})
}

// createError is what Create reports for a failed insert.
func (w *entityWrite) createError(ctx context.Context, err error) error {
	var pgErr *pgconn.PgError
	if w.entityKey == "userrole" && errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.Conflict("active role already exists for this user and scope")
	}
	logEntityAttrFailure(ctx, "db.entity.create.failed", "repository.PostgresEntityRepository.Create", "insert", "entity", w.entityKey, err)
	return err
}

// prepareCreate checks payload, fills what the server sets and builds the
// insert.
func (r *PostgresEntityRepository) prepareCreate(ctx context.Context, entity string, payload map[string]any) (*entityWrite, error) {
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, err
	}
	if err := r.rowPolicy().BeforeCreate(ctx, entityKey, payload); err != nil {
		return nil, err
	}
	payload = normalizeCreatePayload(entityKey, payload)
	payload = injectEntityScopeIntoPayload(entity, entityKey, payload, scope)
	table, err := r.resolveTable(entity)
	if err != nil {
		return nil, err
	}
	r.injectGlobalEntityTenantOnCreate(ctx, table, entityKey, payload, scope)
	if err := refguard.Default().CheckWrite(ctx, r.querier(ctx), table, payload); err != nil {
		return nil, err
	}
	if entityKey == "auditlog" && strings.TrimSpace(scope.CompanyID) == "" {
		typedrepo.DropPayloadColumns(payload, "company_id")
	}
	if entityKey == "userrole" && strings.TrimSpace(scope.TenantID) == "" && !scope.IsSuperAdmin() {
		// Tenant-less writers (signup bootstrap, pre-onboarding setup_admin) may
		// only create their own tenant-less setup_admin role row, never a role
		// inside an existing tenant.
		if strings.TrimSpace(asString(payload["tenant_id"])) != "" ||
			!strings.EqualFold(strings.TrimSpace(asString(payload["role_type"])), "setup_admin") {
			return nil, apperr.Forbidden("tenant scope required to assign roles")
		}
	}
	if entityKey == "userrole" &&
		userRoleRequiresAuthUserID(payload) &&
		strings.TrimSpace(asString(payload["member_id"])) == "" {
		return nil, apperr.BadRequest("member_id is required for active UserRole")
	}

	if strings.TrimSpace(asString(payload["id"])) == "" {
		payload["id"] = uuid.NewString()
	}
	if err := r.checkCustomValues(ctx, entityKey, payload, true); err != nil {
		return nil, err
	}
	r.applyWriteDefaults(ctx, table, entityKey, payload, true)
	unknown, err := r.unknownPayloadColumns(ctx, table, payload)
	if err != nil {
		return nil, err
	}
	if len(unknown) > 0 {
		return nil, apperr.BadRequest(
			fmt.Sprintf("entity %s has no field(s): %s", entity, strings.Join(unknown, ", ")),
		)
	}
	if entityKey == "auditlog" {
		normalizeAuditLogPayload(payload)
	}

	cols, vals, args, err := buildInsertParts(payload)
	if err != nil {
		return nil, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL(
		"INSERT INTO %[1]s (%[2]s) VALUES (%[3]s) RETURNING row_to_json(%[1]s.*)",
		tbl,
		pgkit.LiteralSQL(strings.Join(cols, ", ")),
		pgkit.LiteralSQL(strings.Join(vals, ", ")),
	).SQL()
	if entityKey == "usersession" {
		// User sessions are heartbeat-like writes; upsert by id avoids duplicate-key races
		// when concurrent requests attempt to create the same session.
		assignments := make([]string, 0, len(cols))
		for _, col := range cols {
			if col == "id" {
				continue
			}
			assignments = append(assignments, fmt.Sprintf("%s = EXCLUDED.%s", col, col))
		}
		if len(assignments) == 0 {
			assignments = append(assignments, "id = EXCLUDED.id")
		}
		sql = pgkit.FormatSQL(
			"INSERT INTO %[1]s (%[2]s) VALUES (%[3]s) ON CONFLICT (id) DO UPDATE SET %[4]s RETURNING row_to_json(%[1]s.*)",
			tbl, pgkit.LiteralSQL(strings.Join(cols, ", ")), pgkit.LiteralSQL(strings.Join(vals, ", ")), pgkit.LiteralSQL(strings.Join(assignments, ", ")),
		).SQL()
	}
	return &entityWrite{entity: entity, entityKey: entityKey, table: table, sql: sql, args: args}, nil
}

// normalizeAuditLogPayload guards JSONB NOT NULL columns against explicit NULL writes.
func normalizeAuditLogPayload(payload map[string]any) {
	if payload == nil {
		return
	}
	if payload["changes"] == nil {
		payload["changes"] = map[string]any{}
	}
	if payload["permission_changes"] == nil {
		payload["permission_changes"] = map[string]any{}
	}
}

// companyMovesOnlyThroughMove names the entities whose company a dedicated
// move changes (the catalog's product move); a generic update refuses to.
func companyMovesOnlyThroughMove(entityKey string) bool {
	switch entityKey {
	case "product", "productvariant":
		return true
	default:
		return false
	}
}

func injectEntityScopeIntoPayload(entity, entityKey string, payload map[string]any, scope tenant.Scope) map[string]any {
	if payload == nil {
		payload = map[string]any{}
	}
	if entityKey == "userrole" {
		// UserRole can be tenant-wide (company_id=NULL) or target another company in the same tenant.
		// Inject tenant scope only when missing; never overwrite explicit company_id.
		if strings.TrimSpace(asString(payload["tenant_id"])) == "" && scope.TenantID != "" {
			payload["tenant_id"] = scope.TenantID
		}
		return payload
	}

	behavior := entitypolicy.GetBehavior(entityKey)
	if !behavior.CompanyScoped {
		typedrepo.DropPayloadColumns(payload, "company_id")
	}
	if !behavior.TenantScoped {
		typedrepo.DropPayloadColumns(payload, "tenant_id")
	}
	if scope.TenantID == "" && scope.CompanyID == "" {
		return payload
	}
	if entitypolicy.NormalizeEntity(entity) == "tenant" {
		if tid := tenant.SanitizeID(scope.TenantID); tid != "" {
			payload["id"] = tid
		}
		return payload
	}

	policy := typedrepo.EntityScopePolicy{
		TenantScoped:  behavior.TenantScoped,
		CompanyScoped: behavior.CompanyScoped,
	}
	if behavior.TenantScoped &&
		(entityKey == "userrole" || behavior.Global) &&
		(scope.IsPlatformSuperUser() || scope.IsSuperAdmin()) {
		policy.TenantScoped = false
	}
	typedrepo.InjectScopeFields(payload, typedrepo.PayloadScope{
		TenantID:  tenant.SanitizeID(scope.TenantID),
		CompanyID: tenant.SanitizeID(scope.CompanyID),
	}, policy, typedrepo.PayloadScopeInjectOptions{})
	return payload
}

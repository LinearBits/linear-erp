package decision_table

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Repository is the persistence surface for decision tables.
type Repository interface {
	ListDecisionTables(ctx context.Context, logicKey string) ([]DecisionTable, error)
	ListAllDecisionTables(ctx context.Context, tenantID, companyID string) ([]DecisionTable, error)
	ListAllDecisionTablesWithContent(ctx context.Context, tenantID, companyID string) ([]DecisionTable, error)
	GetDecisionTable(ctx context.Context, id string) (*DecisionTable, error)
	CreateDecisionTable(ctx context.Context, dt *DecisionTable) error
	// CreateSoleDecisionTable creates dt only when its rule has no table yet.
	CreateSoleDecisionTable(ctx context.Context, dt *DecisionTable) error
	UpdateDecisionTable(ctx context.Context, dt *DecisionTable) error
	// UpdateDecisionTableIfVersion writes dt only when the stored version
	// still equals baseVersion.
	UpdateDecisionTableIfVersion(ctx context.Context, dt *DecisionTable, baseVersion int64) error
	DeleteDecisionTable(ctx context.Context, id string) error
}

// Errors of versioned and guarded table writes; both map to HTTP 409.
var (
	ErrVersionConflict = apperr.Conflict("decision table was changed by another session")
	ErrTableExists     = apperr.Conflict("this rule already has a decision table; edit it instead of creating another")
)

type rowScanner interface {
	Scan(dest ...any) error
}

// Store handles decision-table persistence.
type Store struct {
	pool db.Pool
}

// NewStore creates a decision-table persistence store.
func NewStore(pool db.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.pool)
}

func nullable(s string) any {
	return conv.NullIfEmpty(s)
}

const decisionTableColumns = `id, logic_key, COALESCE(name,''), COALESCE(description,''), content,
	COALESCE(draft_status,'draft'), COALESCE(published_revision_id,''), version, created_at, updated_at`

// ListDecisionTables returns a rule's draft tables in creation order, so the
// first table is stable: it is the rule's own table for table-only rules and
// for graph nodes that do not name a table.
func (s *Store) ListDecisionTables(ctx context.Context, logicKey string) ([]DecisionTable, error) {
	sc := tenant.FromContext(ctx)
	if strings.TrimSpace(sc.CompanyID) == "" {
		return []DecisionTable{}, nil
	}
	const q = `SELECT ` + decisionTableColumns + `
		FROM decision_tables
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND deleted_at IS NULL
		ORDER BY created_at, id`
	rows, err := s.querier(ctx).Query(ctx, q, sc.TenantID, sc.CompanyID, logicKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DecisionTable
	for rows.Next() {
		dt, err := scanDecisionTable(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *dt)
	}
	return out, rows.Err()
}

// ListAllDecisionTables fetches every non-deleted decision table for a tenant/company
// in a single query, regardless of logic_key. Used by CanvasDocuments to avoid an
// N+1 query (one SELECT per catalog entry).
func (s *Store) ListAllDecisionTables(ctx context.Context, tenantID, companyID string) ([]DecisionTable, error) {
	if strings.TrimSpace(companyID) == "" {
		return []DecisionTable{}, nil
	}
	const q = `SELECT id, logic_key, COALESCE(name,''), COALESCE(description,''), NULL::jsonb AS content,
		COALESCE(draft_status,'draft'), COALESCE(published_revision_id,''), version, created_at, updated_at
		FROM decision_tables
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		ORDER BY updated_at DESC, id`
	return pagination.ScanCapped(0, func(limit, offset int32) ([]DecisionTable, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{tenantID, companyID}, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []DecisionTable
		for rows.Next() {
			dt, err := scanDecisionTable(rows)
			if err != nil {
				return nil, err
			}
			out = append(out, *dt)
		}
		return out, rows.Err()
	})
}

// ListAllDecisionTablesWithContent fetches every non-deleted decision table for
// a tenant/company including its JDM content, so catalog listings and workflow
// pickers can extract input/output columns without N+1 queries.
func (s *Store) ListAllDecisionTablesWithContent(ctx context.Context, tenantID, companyID string) ([]DecisionTable, error) {
	if strings.TrimSpace(companyID) == "" {
		return []DecisionTable{}, nil
	}
	const q = `SELECT ` + decisionTableColumns + `
		FROM decision_tables
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		ORDER BY updated_at DESC, id`
	return pagination.ScanCapped(0, func(limit, offset int32) ([]DecisionTable, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{tenantID, companyID}, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []DecisionTable
		for rows.Next() {
			dt, err := scanDecisionTable(rows)
			if err != nil {
				return nil, err
			}
			out = append(out, *dt)
		}
		return out, rows.Err()
	})
}

func (s *Store) GetDecisionTable(ctx context.Context, id string) (*DecisionTable, error) {
	sc := tenant.FromContext(ctx)
	if strings.TrimSpace(sc.CompanyID) == "" {
		return nil, workflowrepo.NotFound()
	}
	const q = `SELECT ` + decisionTableColumns + `
		FROM decision_tables
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	dt, err := scanDecisionTable(s.querier(ctx).QueryRow(ctx, q, id, sc.TenantID, sc.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, workflowrepo.NotFound()
	}
	return dt, err
}

func (s *Store) GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error) {
	dt, err := s.GetDecisionTable(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(dt.Content) == 0 {
		return []byte("{}"), nil
	}
	return dt.Content, nil
}

const insertDecisionTableColumns = `(id, tenant_id, company_id, logic_key, name, description, content, draft_status, created_at, updated_at)`

// initialTableVersion is the column default of decision_tables.version.
const initialTableVersion = 1

func insertDecisionTableArgs(dt *DecisionTable) []any {
	return []any{
		dt.ID, dt.TenantID, dt.CompanyID, dt.LogicKey, nullable(dt.Name), nullable(dt.Description),
		dt.Content, dt.DraftStatus, dt.CreatedAt, dt.UpdatedAt,
	}
}

func (s *Store) CreateDecisionTable(ctx context.Context, dt *DecisionTable) error {
	const q = `INSERT INTO decision_tables ` + insertDecisionTableColumns + `
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	if _, err := s.querier(ctx).Exec(ctx, q, insertDecisionTableArgs(dt)...); err != nil {
		return err
	}
	dt.Version = initialTableVersion
	return nil
}

// CreateSoleDecisionTable creates dt unless its rule already has a table.
// Concurrent first saves of one rule are serialized on the rule's resource
// lock, so exactly one of them creates the table.
func (s *Store) CreateSoleDecisionTable(ctx context.Context, dt *DecisionTable) error {
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := coderevision.AcquireResourceLock(ctx, tx, dt.TenantID, dt.CompanyID, coderevision.ResourceLogic, dt.LogicKey); err != nil {
			return err
		}
		const q = `INSERT INTO decision_tables ` + insertDecisionTableColumns + `
			SELECT $1::text, $2::uuid, $3::text, $4::text, $5::text, $6::text, $7::jsonb, $8::text, $9::timestamptz, $10::timestamptz
			WHERE NOT EXISTS (
				SELECT 1 FROM decision_tables
				WHERE tenant_id = $2 AND company_id = $3 AND logic_key = $4 AND deleted_at IS NULL)
			RETURNING version`
		err := tx.QueryRow(ctx, q, insertDecisionTableArgs(dt)...).Scan(&dt.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTableExists
		}
		return err
	})
}

// UpdateDecisionTable writes dt and bumps its version.
func (s *Store) UpdateDecisionTable(ctx context.Context, dt *DecisionTable) error {
	return s.updateDecisionTable(ctx, dt, nil)
}

// UpdateDecisionTableIfVersion writes dt only when the stored version still
// equals baseVersion and reports ErrVersionConflict otherwise.
func (s *Store) UpdateDecisionTableIfVersion(ctx context.Context, dt *DecisionTable, baseVersion int64) error {
	return s.updateDecisionTable(ctx, dt, &baseVersion)
}

func (s *Store) updateDecisionTable(ctx context.Context, dt *DecisionTable, baseVersion *int64) error {
	sc := tenant.FromContext(ctx)
	const q = `UPDATE decision_tables
		SET name = $1, description = $2, content = $3, draft_status = $4, updated_at = $5, version = version + 1
		WHERE id = $6 AND tenant_id = $7 AND company_id = $8 AND deleted_at IS NULL
		  AND ($9::bigint IS NULL OR version = $9)
		RETURNING version`
	err := s.querier(ctx).QueryRow(ctx, q,
		nullable(dt.Name), nullable(dt.Description), dt.Content, dt.DraftStatus, dt.UpdatedAt,
		dt.ID, sc.TenantID, sc.CompanyID, baseVersion,
	).Scan(&dt.Version)
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if baseVersion == nil {
		return workflowrepo.NotFound()
	}
	// No row matched: either the table is gone or its version moved on.
	current, getErr := s.GetDecisionTable(ctx, dt.ID)
	if getErr != nil {
		return getErr
	}
	return ErrVersionConflict.WithDetails(map[string]any{"currentVersion": current.Version})
}

// RestoreDecisionTable writes a snapshot table back as a draft row under its
// original id: it updates the row, brings a soft-deleted row back, or inserts
// it. The id must belong to the same company and rule.
func (s *Store) RestoreDecisionTable(ctx context.Context, dt *DecisionTable) error {
	const q = `INSERT INTO decision_tables ` + insertDecisionTableColumns + `
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE
			SET name = EXCLUDED.name, description = EXCLUDED.description, content = EXCLUDED.content,
			    draft_status = EXCLUDED.draft_status, updated_at = EXCLUDED.updated_at,
			    deleted_at = NULL, version = decision_tables.version + 1
			WHERE decision_tables.tenant_id = EXCLUDED.tenant_id
			  AND decision_tables.company_id = EXCLUDED.company_id
			  AND decision_tables.logic_key = EXCLUDED.logic_key
		RETURNING version`
	err := s.querier(ctx).QueryRow(ctx, q, insertDecisionTableArgs(dt)...).Scan(&dt.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict(fmt.Sprintf("decision table %q belongs to another rule", dt.ID))
	}
	return err
}

// MarkDecisionTablesPublished flags the draft tables that still equal their
// copy in the published revision. A table edited after the revision was
// submitted keeps its draft flag.
func (s *Store) MarkDecisionTablesPublished(ctx context.Context, revisionID string, contentByID map[string]json.RawMessage) error {
	sc := tenant.FromContext(ctx)
	const q = `UPDATE decision_tables SET draft_status = 'published', published_revision_id = $1
		WHERE id = $2 AND tenant_id = $3 AND company_id = $4 AND deleted_at IS NULL AND content = $5::jsonb`
	for id, content := range contentByID {
		if _, err := s.querier(ctx).Exec(ctx, q, revisionID, id, sc.TenantID, sc.CompanyID, []byte(content)); err != nil {
			return fmt.Errorf("mark decision table %q published: %w", id, err)
		}
	}
	return nil
}

func (s *Store) DeleteDecisionTable(ctx context.Context, id string) error {
	sc := tenant.FromContext(ctx)
	const q = `UPDATE decision_tables SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, id, sc.TenantID, sc.CompanyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return workflowrepo.NotFound()
	}
	return nil
}

func scanDecisionTable(row rowScanner) (*DecisionTable, error) {
	var dt DecisionTable
	if err := row.Scan(
		&dt.ID, &dt.LogicKey, &dt.Name, &dt.Description, &dt.Content,
		&dt.DraftStatus, &dt.PublishedRevisionID, &dt.Version, &dt.CreatedAt, &dt.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &dt, nil
}

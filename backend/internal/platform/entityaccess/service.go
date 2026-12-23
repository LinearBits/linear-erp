package entityaccess

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service applies the row and field policy of the generic entity API to one
// caller's reads and writes. The caller is the principal in ctx. The route
// gates (Authorize) are separate: an HTTP route runs them as middleware, any
// other caller runs Authorize before a method here.
type Service struct {
	repo     plugincaps.CRUDPort
	txMgr    db.TxManager
	auth     plugincaps.AuthorizationPort
	services *Resolver
}

// New returns the entity-access service. repo takes the write locks, txMgr
// runs each write in one transaction, auth decides rows and fields, and
// services resolves the CRUD service of an entity.
func New(repo plugincaps.CRUDPort, txMgr db.TxManager, auth plugincaps.AuthorizationPort, services *Resolver) *Service {
	return &Service{repo: repo, txMgr: txMgr, auth: auth, services: services}
}

// FromDeps returns the entity-access service a module opens other modules'
// records with.
func FromDeps(deps pluginkit.ServiceDeps) *Service {
	return New(deps.CRUD, deps.TxMgr, pluginkit.AuthorizationFromRegistry(deps.Registry),
		NewResolver(crud.DefaultRegistry(), deps.CRUD, deps.EventBus, deps.Redis, deps.Outbox, deps.TxMgr))
}

// ServiceFor returns the CRUD service that serves entity.
func (s *Service) ServiceFor(entity string) crud.Service {
	return s.services.Service(entity)
}

// InTx runs fn in one transaction.
func (s *Service) InTx(ctx context.Context, fn func(context.Context) error) error {
	return s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

// LockForWrite row-locks the records a generic write is about to change when
// the write policy depends on their stored state (lifecycle status, protected
// fields). Lifecycle actions take the same lock, so the policy check reads the
// state the write replaces rather than one a concurrent approve or post is
// about to overwrite. It must run inside the write's transaction.
func (s *Service) LockForWrite(ctx context.Context, entity string, ids []string) error {
	if !entitypolicy.HasStateDependentWriteRules(entity) {
		return nil
	}
	return s.lockRows(ctx, entity, ids)
}

// lockRows row-locks ids of entity for the rest of the transaction.
func (s *Service) lockRows(ctx context.Context, entity string, ids []string) error {
	if s.repo == nil || len(ids) == 0 {
		return nil
	}
	in := make([]any, len(ids))
	for i, id := range ids {
		in[i] = id
	}
	_, _, err := s.repo.ListForUpdate(ctx, entity, map[string]any{"id": map[string]any{"$in": in}}, int32(len(ids)), 0)
	return err
}

// InScope reports whether row is inside the caller's data scope.
func (s *Service) InScope(ctx context.Context, entity string, row map[string]any) bool {
	if isRevisionEntity(entity) && !s.revisedRecordReadable(ctx, row) {
		return false
	}
	return !foreignTenantRow(ctx, entity, row) && s.auth.PassesDataScope(ctx, entity, row)
}

// foreignTenantRow reports a row of the tenants table that is not the
// caller's own tenant. That table has no tenant_id for the repository to scope
// a read by id with (lists pin the row id, tenant.EnforceTenantScope), so the
// entity API refuses the row here. Platform operators reach every tenant.
func foreignTenantRow(ctx context.Context, entity string, row map[string]any) bool {
	if entitypolicy.NormalizeEntity(entity) != "tenant" {
		return false
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.IsSuperAdmin() {
		return false
	}
	return strings.TrimSpace(fmt.Sprint(row["id"])) != scope.TenantID
}

// InScopeFor reports whether row is inside the caller's data scope for action:
// a role that reads the whole company does not let its holder change records
// that another of their roles lets them change only as their own.
func (s *Service) InScopeFor(ctx context.Context, entity string, row map[string]any, action string) bool {
	return s.InScope(plugincaps.WithRecordAction(ctx, action), entity, row)
}

// CheckWrittenRow refuses a create or update (action) whose resulting row
// falls outside the caller's data scope; returned inside the write
// transaction, it rolls the write back.
func (s *Service) CheckWrittenRow(ctx context.Context, entity string, row map[string]any, action string) error {
	if !s.InScopeFor(ctx, entity, row, action) {
		return apperr.Forbidden("the record would fall outside your data scope")
	}
	return nil
}

// Writable removes the fields the caller may not write for action from a
// client payload.
func (s *Service) Writable(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return s.auth.StripUnpermittedFields(ctx, entity, data, action)
}

// Readable removes the fields the caller may not read from row.
func (s *Service) Readable(ctx context.Context, entity string, row map[string]any) map[string]any {
	row = s.auth.StripReadRestrictedFields(ctx, entity, row)
	if isRevisionEntity(entity) {
		row = s.readableRevisionRow(ctx, row)
	}
	return row
}

// ReadableRows drops the rows outside the caller's data scope and removes the
// fields the caller may not read from the rest.
func (s *Service) ReadableRows(ctx context.Context, entity string, rows []map[string]any) []map[string]any {
	if len(rows) == 0 {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if s.InScope(ctx, entity, row) {
			out = append(out, s.Readable(ctx, entity, row))
		}
	}
	return out
}

// ScopeFilters validates client list filters against the entity's filter
// allowlist and adds the caller's data-scope constraints.
func (s *Service) ScopeFilters(ctx context.Context, entity string, filters map[string]any) (map[string]any, error) {
	if err := entitypolicy.ValidateFilterFields(entity, filters); err != nil {
		return nil, err
	}
	scoped := maps.Clone(filters)
	if scoped == nil {
		scoped = map[string]any{}
	}
	return s.auth.ApplyDataScopeToFilters(ctx, entity, scoped), nil
}

// ScopeColumns lists the columns InScope reads off a row for this caller: the
// columns of its data-scope filter and, for an owner filter, the other columns
// a table may record its owner in. A list has to select them for its rows to
// pass the check. It is empty for a caller who sees every row.
func (s *Service) ScopeColumns(ctx context.Context, entity string) []string {
	var columns []string
	for key, value := range s.auth.ApplyDataScopeToFilters(ctx, entity, map[string]any{}) {
		if alternatives, ok := value.(entitypolicy.RowAlternatives); ok {
			columns = append(columns, alternatives.Columns()...)
			continue
		}
		columns = append(columns, key)
	}
	slices.Sort(columns)
	columns = slices.Compact(columns)
	if slices.Contains(columns, "created_by") {
		columns = append(columns, "created_by_id", "user_id")
	}
	return columns
}

// Get returns one record the caller may see, without the fields it may not
// read.
func (s *Service) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	row, err := s.ServiceFor(entity).Get(ctx, id)
	if err != nil {
		return nil, apperr.Wrap("entity get "+entity, err)
	}
	if !s.InScope(ctx, entity, row) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	return s.Readable(ctx, entity, row), nil
}

// List returns one page of the records the caller may see and their total
// count. The page size is clamped to the entity's maximum. Rows are whole
// records, as Get returns them: the callers are automations, which read fields
// the lean list projection of the big entities leaves out (an invoice's lines
// and currency, a task's description), and a client filter cannot ask for them.
func (s *Service) List(ctx context.Context, entity string, filters map[string]any, limit, offset int) ([]map[string]any, int64, error) {
	scoped, err := s.ScopeFilters(ctx, entity, filters)
	if err != nil {
		return nil, 0, err
	}
	scoped["__full_row"] = true
	// A list counts its rows only when asked to, and a client filter cannot ask.
	rows, total, err := s.ServiceFor(entity).List(ctx, pagination.IncludeTotal(scoped), int32(PageSize(entity, limit)), int32(max(offset, 0)))
	if err != nil {
		return nil, 0, err
	}
	return s.ReadableRows(ctx, entity, rows), total, nil
}

// Create writes a new record from a client payload: fields the caller may not
// write are dropped, the generic-write policy is applied, and a row that would
// land outside the caller's data scope is rolled back.
func (s *Service) Create(ctx context.Context, entity string, data map[string]any) (map[string]any, error) {
	data = s.Writable(ctx, entity, maps.Clone(data), plugincaps.ActionCreate)
	if err := entitypolicy.PrepareGenericCreate(entity, data); err != nil {
		return nil, err
	}
	svc := s.ServiceFor(entity)
	var created map[string]any
	err := s.InTx(ctx, func(ctx context.Context) error {
		row, err := svc.Create(ctx, data)
		if err != nil {
			// A domain refusal is shown to the user as it is; only an
			// unclassified failure gets the operation for context.
			var appErr *apperr.AppError
			if errors.As(err, &appErr) {
				return err
			}
			return apperr.Wrap("entity create "+entity, err)
		}
		created = row
		return s.CheckWrittenRow(ctx, entity, row, plugincaps.ActionCreate)
	})
	if err != nil {
		return nil, err
	}
	return s.Readable(ctx, entity, created), nil
}

// Update patches a record the caller may see. The stored row is locked while
// the generic-write policy is checked against it and the patch is applied.
func (s *Service) Update(ctx context.Context, entity, id string, patch map[string]any) (map[string]any, error) {
	return s.UpdateIf(ctx, entity, id, patch, nil)
}

// UpdateIf is Update with a precondition on the stored row: current, when
// set, is asked under the row lock whether the row is still the version the
// caller edited (an If-Match), and a false answer refuses the write with 412
// instead of overwriting someone else's save.
func (s *Service) UpdateIf(ctx context.Context, entity, id string, patch map[string]any, current func(existing map[string]any) bool) (map[string]any, error) {
	patch = s.Writable(ctx, entity, maps.Clone(patch), plugincaps.ActionEdit)
	svc := s.ServiceFor(entity)
	var updated map[string]any
	err := s.InTx(ctx, func(ctx context.Context) error {
		// A precondition compares the stored row with the copy the caller
		// edited: without a lock two saves carrying the same version would both
		// pass and the second would overwrite the first.
		if current != nil {
			if err := s.lockRows(ctx, entity, []string{id}); err != nil {
				return err
			}
		}
		existing, err := s.lockedRow(ctx, svc, entity, id, plugincaps.ActionEdit)
		if err != nil {
			return err
		}
		if current != nil && !current(existing) {
			return apperr.PreconditionFailed("this record was changed by someone else; reload it and apply your changes again")
		}
		if err := entitypolicy.PrepareGenericUpdate(entity, existing, patch); err != nil {
			return err
		}
		updated, err = svc.Update(ctx, id, patch)
		if err != nil {
			return err
		}
		return s.CheckWrittenRow(ctx, entity, updated, plugincaps.ActionEdit)
	})
	if err != nil {
		return nil, err
	}
	return s.Readable(ctx, entity, updated), nil
}

// Delete removes a record the caller may see, under the same row lock and
// lifecycle rules as Update.
func (s *Service) Delete(ctx context.Context, entity, id string) error {
	svc := s.ServiceFor(entity)
	return s.InTx(ctx, func(ctx context.Context) error {
		existing, err := s.lockedRow(ctx, svc, entity, id, plugincaps.ActionDelete)
		if err != nil {
			return err
		}
		if err := s.CheckImportBatchDelete(ctx, entity, existing); err != nil {
			return err
		}
		if err := entitypolicy.CheckGenericDelete(entity, existing); err != nil {
			return err
		}
		return svc.Delete(ctx, id)
	})
}

// CheckImportBatchDelete refuses deleting a record an import created unless
// the caller may delete import history: removing imported rows one by one
// would otherwise sidestep the import rollback permission.
func (s *Service) CheckImportBatchDelete(ctx context.Context, entity string, row map[string]any) error {
	if entitypolicy.NormalizeEntity(entity) == "importhistory" {
		return nil
	}
	if importBatchID(row) == "" {
		return nil
	}
	if err := s.auth.CheckPermission(ctx, "importhistory", plugincaps.ActionDelete); err != nil {
		return apperr.Forbidden("deleting import-batch records requires import_history delete permission")
	}
	return nil
}

// lockedRow locks and returns the stored row a write (action) is about to
// change, refusing one outside the caller's data scope for it. It must run inside the write's
// transaction.
func (s *Service) lockedRow(ctx context.Context, svc crud.Service, entity, id, action string) (map[string]any, error) {
	if err := s.LockForWrite(ctx, entity, []string{id}); err != nil {
		return nil, err
	}
	existing, err := svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !s.InScopeFor(ctx, entity, existing, action) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	return existing, nil
}

func importBatchID(row map[string]any) string {
	switch v := row["import_batch_id"].(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

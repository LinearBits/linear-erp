package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/constants"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A comment is read with the record it is on: a caller who may not view the
// record (no view right on its type, outside their company or data scope)
// does not read, post or change its discussion. comment:view alone is not
// enough. A list that names no record keeps to the caller's own comments,
// except for admins, who read every record anyway.

// noCommentID is an id no record has: a filter on it matches nothing.
const noCommentID = "00000000-0000-0000-0000-000000000000"

// RecordReader reads one record of any entity in the caller's scope
// (plugincaps.CRUDPort satisfies it).
type RecordReader interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

type recordReadRouter struct {
	crud plugincaps.CRUDPort
}

func (r recordReadRouter) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if !strings.EqualFold(entity, "Comment") {
		if svc := crud.Get(entity); svc != nil {
			return svc.Get(ctx, id)
		}
	}
	if r.crud == nil {
		return nil, apperr.NotFound(entity, id)
	}
	return r.crud.Get(ctx, entity, id)
}

// NewCommentReadService is the Comment service the entities API serves.
func NewCommentReadService(deps pluginkit.ServiceDeps) crud.Service {
	return newCommentReadService(NewCommentService(deps), recordReadRouter{crud: deps.CRUD}, pluginkit.AuthorizationFromRegistry(deps.Registry))
}

func newCommentReadService(svc crud.Service, records RecordReader, authz plugincaps.AuthorizationPort) *commentReadService {
	return &commentReadService{Service: svc, records: records, authz: authz, notes: registeredNotifications}
}

type commentReadService struct {
	crud.Service
	records RecordReader
	authz   plugincaps.AuthorizationPort
	notes   func() notificationWriter
}

// Config keeps the wrapped service's entity config visible to the registry
// and the entities API (archivable/voidable checks).
func (c *commentReadService) Config() crud.EntityConfig {
	if cfg, ok := c.Service.(interface{ Config() crud.EntityConfig }); ok {
		return cfg.Config()
	}
	return crud.EntityConfig{}
}

// mayReadRecord reports whether the caller may view the record entityType/entityID.
func (c *commentReadService) mayReadRecord(ctx context.Context, entityType, entityID string) bool {
	return mayReadRecord(ctx, c.authz, c.records, entityType, entityID)
}

// mayReadRecord reports whether ctx's user may view the record
// entityType/entityID: the type's view right, a record their scope reads, and
// their data scope.
func mayReadRecord(ctx context.Context, authz plugincaps.AuthorizationPort, records RecordReader, entityType, entityID string) bool {
	entityType, entityID = strings.TrimSpace(entityType), strings.TrimSpace(entityID)
	if entityType == "" || entityID == "" || authz == nil || records == nil {
		return false
	}
	if err := authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), entityType, plugincaps.ActionView); err != nil {
		return false
	}
	row, err := records.Get(ctx, entityType, entityID)
	if err != nil || row == nil {
		return false
	}
	return authz.PassesDataScope(ctx, entityType, row)
}

func (c *commentReadService) mayReadComment(ctx context.Context, row map[string]any) bool {
	return row != nil && c.mayReadRecord(ctx, conv.AsString(row["entity_type"]), conv.AsString(row["entity_id"]))
}

func readsEveryRecord(ctx context.Context) bool {
	scope := tenant.FromContext(ctx)
	return !scope.IsCustomer() && (tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role))
}

// narrow is filters cut down to the comments the caller may read: one
// readable record's, or with no record named, their own.
func (c *commentReadService) narrow(ctx context.Context, filters map[string]any) map[string]any {
	out := maps.Clone(filters)
	if out == nil {
		out = map[string]any{}
	}
	entityType, typed := out["entity_type"].(string)
	entityID, named := out["entity_id"].(string)
	if typed && named && strings.TrimSpace(entityType) != "" && strings.TrimSpace(entityID) != "" {
		if !c.mayReadRecord(ctx, entityType, entityID) {
			out["id"] = noCommentID
		}
		return out
	}
	if readsEveryRecord(ctx) {
		return out
	}
	if caller := strings.TrimSpace(tenant.FromContext(ctx).UserID); caller != "" {
		out["created_by_id"] = caller
	} else {
		out["id"] = noCommentID
	}
	return out
}

func (c *commentReadService) keep(ctx context.Context, rows []map[string]any) ([]map[string]any, bool) {
	return c.keepSeen(ctx, rows, map[[2]string]bool{})
}

// keepSeen is keep with the record decisions cached in seen across calls.
func (c *commentReadService) keepSeen(ctx context.Context, rows []map[string]any, seen map[[2]string]bool) ([]map[string]any, bool) {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		key := [2]string{conv.AsString(row["entity_type"]), conv.AsString(row["entity_id"])}
		readable, checked := seen[key]
		if !checked {
			readable = c.mayReadComment(ctx, row)
			seen[key] = readable
		}
		if readable {
			out = append(out, row)
		}
	}
	return out, len(out) != len(rows)
}

func (c *commentReadService) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := c.Service.Get(ctx, id)
	if err != nil || row == nil {
		return row, err
	}
	if !c.mayReadComment(ctx, row) {
		// The same answer as an id that does not exist.
		return nil, apperr.NotFound("Comment", id)
	}
	return row, nil
}

func (c *commentReadService) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return c.Service.List(ctx, c.narrow(ctx, filters), limit, offset)
}

func (c *commentReadService) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	return c.Service.ListData(ctx, c.narrow(ctx, filters), limit, offset)
}

func (c *commentReadService) Count(ctx context.Context, filters map[string]any) (int64, error) {
	return c.Service.Count(ctx, c.narrow(ctx, filters))
}

func (c *commentReadService) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	return c.Service.ListWithCursor(ctx, c.narrow(ctx, filters), limit, cursor)
}

func (c *commentReadService) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	params.Filters = c.narrow(ctx, params.Filters)
	return c.Service.QueryPage(ctx, params)
}

func (c *commentReadService) CountAdvanced(ctx context.Context, params plugincaps.QueryPageParams) (int64, error) {
	params.Filters = c.narrow(ctx, params.Filters)
	return c.Service.CountAdvanced(ctx, params)
}

// Search takes no filter: the comments on records the caller may not read are dropped.
func (c *commentReadService) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	rows, err := c.Service.Search(ctx, query, limit)
	if err != nil {
		return rows, err
	}
	kept, _ := c.keep(ctx, rows)
	return kept, nil
}

// commentSearchScanCap bounds how many matches one search page walks to count
// the readable ones.
const commentSearchScanCap = 10 * constants.MaxSearchLimit

// SearchPage pages through the matches the caller may read: the total counts
// only those, so it neither reveals hidden comments nor hides later pages.
// Matches past commentSearchScanCap are counted unchecked and served from the
// stored page, filtered.
func (c *commentReadService) SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error) {
	if limit <= 0 {
		limit = constants.DefaultSearchLimit
	}
	limit = min(limit, constants.MaxSearchLimit)
	offset = max(offset, 0)
	seen := map[[2]string]bool{}
	var readable []map[string]any
	scanned, unscanned := 0, int64(0)
	for scanned < commentSearchScanCap {
		rows, total, err := c.Service.SearchPage(ctx, query, constants.MaxSearchLimit, scanned)
		if err != nil {
			return nil, 0, err
		}
		kept, _ := c.keepSeen(ctx, rows, seen)
		readable = append(readable, kept...)
		scanned += len(rows)
		if len(rows) < constants.MaxSearchLimit {
			unscanned = 0
			break
		}
		unscanned = max(total-int64(scanned), 0)
	}
	total := int64(len(readable)) + unscanned
	out := pagination.Slice(readable, offset, limit)
	rawOffset := scanned + max(offset-len(readable), 0)
	for unscanned > 0 && len(out) < limit {
		rows, _, err := c.Service.SearchPage(ctx, query, limit, rawOffset)
		if err != nil {
			return nil, 0, err
		}
		if len(rows) == 0 {
			break
		}
		kept, _ := c.keepSeen(ctx, rows, seen)
		need := limit - len(out)
		if len(kept) > need {
			kept = kept[:need]
		}
		out = append(out, kept...)
		rawOffset += len(rows)
		if len(rows) < limit {
			break
		}
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, total, nil
}

// requireRecord refuses a comment on a record the caller may not view.
func (c *commentReadService) requireRecord(ctx context.Context, data map[string]any) error {
	if !c.mayReadRecord(ctx, conv.AsString(data["entity_type"]), conv.AsString(data["entity_id"])) {
		return apperr.NotFound("record", strings.TrimSpace(conv.AsString(data["entity_id"])))
	}
	return nil
}

func (c *commentReadService) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	if err := requireCommentRecord(data); err != nil {
		return nil, err
	}
	if err := c.requireRecord(ctx, data); err != nil {
		return nil, err
	}
	created, err := c.Service.Create(ctx, data)
	if err == nil {
		c.notifyMentions(ctx, created, nil)
	}
	return created, err
}

func (c *commentReadService) BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error) {
	for _, data := range items {
		if err := requireCommentRecord(data); err != nil {
			return nil, err
		}
		if err := c.requireRecord(ctx, data); err != nil {
			return nil, err
		}
	}
	created, err := c.Service.BatchCreate(ctx, items)
	if err == nil {
		for _, row := range created {
			c.notifyMentions(ctx, row, nil)
		}
	}
	return created, err
}

func (c *commentReadService) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	before, err := c.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	mentioned := readMentions(before["mentions"])
	updated, err := c.Service.Update(ctx, id, data)
	if err == nil {
		c.notifyMentions(ctx, updated, mentioned)
	}
	return updated, err
}

func (c *commentReadService) Delete(ctx context.Context, id string) error {
	if _, err := c.Get(ctx, id); err != nil {
		return err
	}
	return c.Service.Delete(ctx, id)
}

func (c *commentReadService) BatchDelete(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if _, err := c.Get(ctx, id); err != nil {
			return err
		}
	}
	return c.Service.BatchDelete(ctx, ids)
}

var _ crud.Service = (*commentReadService)(nil)

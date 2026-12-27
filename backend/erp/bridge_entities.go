package erp

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	erpapp "github.com/LinearBits/linear-erp/internal/platform/app"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	defaultERPRecordLimit = 20
	maxERPRecordLimit     = 50
)

type erpEntitySession struct {
	ws        WorkspaceSummary
	companyID string
	scoped    context.Context
	services  *erpapp.ModuleServices
	auth      plugincaps.AuthorizationPort
	repo      plugincaps.CRUDPort
	access    *entityaccess.Service
	preloaded map[string]bool
}

func (r *Runtime) openERPEntitySession(
	ctx context.Context,
	profileID, verifiedEmail, tenantID, companyID string,
	silent bool,
) (*erpEntitySession, error) {
	if r == nil || r.app == nil {
		return nil, &erpcontract.ClientError{Status: 503, Message: "ERP runtime unavailable"}
	}
	if strings.TrimSpace(profileID) == "" || strings.TrimSpace(verifiedEmail) == "" {
		return nil, &erpcontract.ClientError{Status: 403, Message: "verified account email required for ERP access"}
	}
	targetTenant := strings.TrimSpace(tenantID)
	if targetTenant == "" {
		return nil, &erpcontract.ClientError{Status: 400, Message: "tenantId is required"}
	}
	services := r.app.ModuleServices()
	if services == nil || services.Deps.CRUD == nil || services.EntityRegistry == nil || services.CRUDRegistry == nil {
		return nil, &erpcontract.ClientError{Status: 503, Message: "ERP entity services unavailable"}
	}
	workspaces, err := r.ListWorkspacesForProfile(ctx, profileID, verifiedEmail)
	if err != nil {
		return nil, fmt.Errorf("erp entities list workspaces: %w", err)
	}
	var ws WorkspaceSummary
	found := false
	for _, candidate := range workspaces {
		if candidate.TenantID == targetTenant {
			ws = candidate
			found = true
			break
		}
	}
	if !found {
		return nil, &erpcontract.ClientError{Status: 403, Message: "workspace not found or access denied"}
	}
	targetCompany := strings.TrimSpace(companyID)
	if targetCompany == "" {
		targetCompany = strings.TrimSpace(ws.DefaultCompanyID)
	}
	if targetCompany == "" && len(ws.Companies) > 0 {
		targetCompany = strings.TrimSpace(ws.Companies[0].ID)
	}
	if targetCompany == "" {
		return nil, &erpcontract.ClientError{Status: 400, Message: "companyId is required for this workspace"}
	}
	cl, err := r.resolveTenantSessionClaims(ctx, profileID, verifiedEmail, ws.TenantID, targetCompany, erpcontract.SignInFrom(ctx).At)
	if err != nil {
		return nil, toMCPClientError(err)
	}
	if err := r.checkHostAccess(ctx, cl.TenantID, cl.UserID); err != nil {
		return nil, err
	}
	scoped := memberScope(ctx, cl)
	if silent {
		scoped = plugincaps.WithSilentPermissionCheck(scoped)
	}
	auth := pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)
	repo := services.Deps.CRUD
	resolver := entityaccess.NewResolver(
		services.CRUDRegistry,
		repo,
		services.Deps.EventBus,
		services.Deps.Redis,
		services.Deps.Outbox,
		services.Deps.TxMgr,
	)
	access := entityaccess.New(repo, services.Deps.TxMgr, auth, resolver)
	preloaded := make(map[string]bool, len(ws.EnabledModules))
	for _, mod := range ws.EnabledModules {
		if code := strings.ToLower(strings.TrimSpace(mod)); code != "" {
			preloaded[code] = true
		}
	}
	return &erpEntitySession{
		ws:        ws,
		companyID: cl.CompanyID,
		scoped:    scoped,
		services:  services,
		auth:      auth,
		repo:      repo,
		access:    access,
		preloaded: preloaded,
	}, nil
}

func (r *Runtime) resolveERPEntityDef(ctx context.Context, s *erpEntitySession, entity string) (entityregistry.EntityDefinition, string, error) {
	name := strings.TrimSpace(entity)
	if name == "" {
		return entityregistry.EntityDefinition{}, "", &erpcontract.ClientError{Status: 400, Message: "entity is required"}
	}
	def, ok := s.services.EntityRegistry.Get(name)
	if !ok || def.Internal || isMCPEntityBlocked(def.CanonicalName) {
		return entityregistry.EntityDefinition{}, "", &erpcontract.ClientError{Status: 404, Message: "ERP entity not available"}
	}
	mod, hasMod := s.services.CRUDRegistry.ModuleOwner(def.CanonicalName)
	if hasMod && mod != "" {
		enabled := s.preloaded[strings.ToLower(mod)]
		if !enabled {
			enabled = r.pluginOn(ctx, s.ws.TenantID, mod)
		}
		if !enabled {
			return entityregistry.EntityDefinition{}, "", &erpcontract.ClientError{Status: 403, Message: "module for this ERP entity is not enabled in this workspace"}
		}
	}
	return def, mod, nil
}

func (r *Runtime) buildEntityDescriptor(ctx context.Context, s *erpEntitySession, def entityregistry.EntityDefinition, mod string) erpcontract.ERPEntityDescriptor {
	beh := entitypolicy.GetBehavior(def.CanonicalName)
	canRead := entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionView) == nil
	readOnly := isMCPEntityReadOnly(def)
	canCreate := !readOnly && entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionCreate) == nil
	canEdit := !readOnly && entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionEdit) == nil
	return erpcontract.ERPEntityDescriptor{
		Entity:        def.CanonicalName,
		Module:        mod,
		TenantScoped:  beh.TenantScoped,
		CompanyScoped: beh.CompanyScoped,
		Archivable:    beh.Archivable,
		Voidable:      beh.Voidable,
		SoftDeletable: beh.SoftDeletable,
		CanRead:       canRead,
		CanCreate:     canCreate,
		CanEdit:       canEdit,
		FilterFields:  slices.Clone(entitypolicy.AllowedFilterFields(def.CanonicalName)),
		SortFields:    slices.Clone(entitypolicy.AllowedSortFields(def.CanonicalName)),
	}
}

// ListWorkspaceEntities enumerates enabled, non-blocked ERP entities visible to
// the verified member in the given workspace company.
func (r *Runtime) ListWorkspaceEntities(ctx context.Context, profileID, verifiedEmail, tenantID, companyID string) ([]erpcontract.ERPEntityDescriptor, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, tenantID, companyID, true)
	if err != nil {
		return nil, err
	}
	defs := s.services.EntityRegistry.GetAPIEntities()
	out := make([]erpcontract.ERPEntityDescriptor, 0, len(defs))
	modEnabled := make(map[string]bool)
	for _, def := range defs {
		if def.Internal || isMCPEntityBlocked(def.CanonicalName) {
			continue
		}
		mod, hasMod := s.services.CRUDRegistry.ModuleOwner(def.CanonicalName)
		if hasMod && mod != "" {
			key := strings.ToLower(mod)
			enabled, known := modEnabled[key]
			if !known {
				enabled = s.preloaded[key]
				if !enabled {
					enabled = r.pluginOn(ctx, s.ws.TenantID, mod)
				}
				modEnabled[key] = enabled
			}
			if !enabled {
				continue
			}
		}
		desc := r.buildEntityDescriptor(ctx, s, def, mod)
		if !desc.CanRead && !desc.CanCreate && !desc.CanEdit {
			continue
		}
		out = append(out, desc)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Entity < out[j].Entity
	})
	return out, nil
}

func (r *Runtime) DescribeWorkspaceEntity(ctx context.Context, profileID, verifiedEmail, tenantID, companyID, entity string) (*erpcontract.ERPEntitySchema, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, tenantID, companyID, true)
	if err != nil {
		return nil, err
	}
	def, mod, err := r.resolveERPEntityDef(ctx, s, entity)
	if err != nil {
		return nil, err
	}
	desc := r.buildEntityDescriptor(ctx, s, def, mod)
	if !desc.CanRead && !desc.CanCreate && !desc.CanEdit {
		return nil, &erpcontract.ClientError{Status: 403, Message: "you do not have permission for this ERP entity"}
	}
	beh := entitypolicy.GetBehavior(def.CanonicalName)
	restricted := make(map[string]bool, len(beh.RestrictedFields))
	for _, f := range beh.RestrictedFields {
		restricted[strings.ToLower(strings.TrimSpace(f))] = true
	}
	schema := &erpcontract.ERPEntitySchema{
		ERPEntityDescriptor: desc,
		RestrictedFields:    slices.Clone(beh.RestrictedFields),
		InitialStatuses:     slices.Clone(def.AllowedStatuses),
		HasLifecycleRule:    entitypolicy.HasLifecycleStatusRule(def.CanonicalName),
	}
	if def.DefaultStatus != "" {
		schema.Notes = "Default status on create: " + def.DefaultStatus + "."
	}
	if schema.HasLifecycleRule {
		if schema.Notes != "" {
			schema.Notes += " "
		}
		schema.Notes += "Status changes are lifecycle-guarded; restricted statuses must use domain workflow actions."
	}
	if isMCPEntityReadOnly(def) {
		if schema.Notes != "" {
			schema.Notes += " "
		}
		schema.Notes += "Read-only entity; generic creates and updates are disabled."
	}

	if r.app.DBPool() != nil && strings.TrimSpace(def.TableName) != "" {
		pgSchema := strings.TrimSpace(def.Schema)
		var colQuery string
		var colArgs []any
		if pgSchema != "" {
			colQuery = `
				SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull, pg_get_expr(ad.adbin, ad.adrelid)
				FROM pg_attribute a
				JOIN pg_class c ON c.oid = a.attrelid
				JOIN pg_namespace n ON n.oid = c.relnamespace
				LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
				WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
				ORDER BY a.attnum`
			colArgs = []any{pgSchema, def.TableName}
		} else {
			colQuery = `
				SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull, pg_get_expr(ad.adbin, ad.adrelid)
				FROM pg_attribute a
				JOIN pg_class c ON c.oid = a.attrelid
				LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
				WHERE pg_table_is_visible(c.oid) AND c.relname = $1 AND a.attnum > 0 AND NOT a.attisdropped
				ORDER BY a.attnum`
			colArgs = []any{def.TableName}
		}
		rows, qErr := r.app.DBPool().Query(ctx, colQuery, colArgs...)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var colName, dataType string
				var isNullable bool
				var colDefault *string
				if scanErr := rows.Scan(&colName, &dataType, &isNullable, &colDefault); scanErr != nil {
					continue
				}
				if isMCPColumnSecret(colName) {
					continue
				}
				lower := strings.ToLower(colName)
				isRestricted := mcpGlobalRestrictedColumns[lower] || restricted[lower] || (entitypolicy.NormalizeEntity(def.CanonicalName) == "employee" && lower == "user_id")
				writable := (desc.CanCreate || desc.CanEdit) && !isRestricted && lower != "id"
				defStr := ""
				if colDefault != nil {
					defStr = *colDefault
				}
				schema.Columns = append(schema.Columns, erpcontract.ERPEntityColumn{
					Name:       colName,
					DataType:   dataType,
					Nullable:   isNullable,
					Default:    defStr,
					Writable:   writable,
					Restricted: isRestricted,
				})
				schema.ReadableFields = append(schema.ReadableFields, colName)
				if writable {
					schema.WritableFields = append(schema.WritableFields, colName)
				}
			}
		}
	}
	return schema, nil
}

// ListWorkspaceRecords lists paginated ERP records authorized for the member.
func (r *Runtime) ListWorkspaceRecords(ctx context.Context, profileID, verifiedEmail string, params erpcontract.ERPEntityListParams) (*erpcontract.ERPEntityListResult, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, params.TenantID, params.CompanyID, false)
	if err != nil {
		return nil, err
	}
	def, _, err := r.resolveERPEntityDef(ctx, s, params.Entity)
	if err != nil {
		return nil, err
	}
	if err := entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionView); err != nil {
		return nil, toMCPClientError(err)
	}
	if hasInternalKeys(params.Filters) {
		return nil, &erpcontract.ClientError{Status: 400, Message: "internal filter keys starting with __ are not allowed"}
	}
	sortField := strings.TrimPrefix(strings.TrimSpace(params.Sort), "-")
	if err := s.access.CheckReadableQuery(s.scoped, def.CanonicalName, params.Filters, sortField); err != nil {
		return nil, toMCPClientError(err)
	}
	limit := params.Limit
	if limit <= 0 {
		limit = defaultERPRecordLimit
	}
	if limit > maxERPRecordLimit {
		limit = maxERPRecordLimit
	}
	offset := max(params.Offset, 0)
	filters := maps.Clone(params.Filters)
	if filters == nil {
		filters = map[string]any{}
	}
	delete(filters, "tenant_id")
	companyScoped := entitypolicy.IsCompanyScoped(def.CanonicalName)
	if companyScoped {
		filters["company_id"] = s.companyID
	} else {
		delete(filters, "company_id")
	}
	if entitypolicy.IsSoftDeletable(def.CanonicalName) {
		if _, set := filters["deleted_at"]; !set {
			filters["deleted_at"] = nil
		}
	}

	query := strings.TrimSpace(params.Query)
	sortExpr := strings.TrimSpace(params.Sort)
	if query != "" || sortExpr != "" {
		if sortExpr != "" {
			if !entitypolicy.IsAllowedSortField(def.CanonicalName, sortField) {
				return nil, &erpcontract.ClientError{Status: 400, Message: "unsupported sort field for " + def.CanonicalName}
			}
		} else {
			sortExpr = "-updated_at"
		}
		scopedFilters, err := s.access.ScopeFilters(s.scoped, def.CanonicalName, filters)
		if err != nil {
			return nil, toMCPClientError(err)
		}
		var searchFields []string
		if query != "" {
			candidates := make([]string, 0, len(entitypolicy.AllowedFilterFields(def.CanonicalName)))
			for _, f := range entitypolicy.AllowedFilterFields(def.CanonicalName) {
				if f == "id" || f == "tenant_id" || f == "company_id" || f == "created_at" || f == "updated_at" || f == "deleted_at" || f == "archived" {
					continue
				}
				candidates = append(candidates, f)
			}
			searchFields = platformauth.ReadableSearchFields(s.scoped, def.CanonicalName, candidates)
		}
		rows, err := s.repo.QueryEntityData(s.scoped, def.CanonicalName, plugincaps.QueryPageParams{
			Query:        query,
			SearchFields: searchFields,
			Filters:      scopedFilters,
			Limit:        int32(limit),
			Offset:       int32(offset),
			Sort:         sortExpr,
		})
		if err != nil {
			return nil, toMCPClientError(err)
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			if companyScoped && conv.AsString(row["company_id"]) != s.companyID {
				continue
			}
			if !s.access.InScope(s.scoped, def.CanonicalName, row) {
				continue
			}
			out = append(out, stripMCPSecrets(s.access.Readable(s.scoped, def.CanonicalName, row)))
		}
		return &erpcontract.ERPEntityListResult{
			Entity:    def.CanonicalName,
			TenantID:  s.ws.TenantID,
			CompanyID: s.companyID,
			Records:   out,
			Total:     int64(len(out)),
			Limit:     limit,
			Offset:    offset,
		}, nil
	}

	rows, total, err := s.access.List(s.scoped, def.CanonicalName, filters, limit, offset)
	if err != nil {
		return nil, toMCPClientError(err)
	}
	return &erpcontract.ERPEntityListResult{
		Entity:    def.CanonicalName,
		TenantID:  s.ws.TenantID,
		CompanyID: s.companyID,
		Records:   stripMCPSecretsList(rows),
		Total:     total,
		Limit:     limit,
		Offset:    offset,
	}, nil
}

// GetWorkspaceRecord reads one ERP record strictly scoped to the member's company and RBAC.
func (r *Runtime) GetWorkspaceRecord(ctx context.Context, profileID, verifiedEmail, tenantID, companyID, entity, id string) (*erpcontract.ERPEntityRecordResult, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, tenantID, companyID, false)
	if err != nil {
		return nil, err
	}
	def, _, err := r.resolveERPEntityDef(ctx, s, entity)
	if err != nil {
		return nil, err
	}
	if err := entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionView); err != nil {
		return nil, toMCPClientError(err)
	}
	cleanID, err := entityid.ValidateParam("id", strings.TrimSpace(id))
	if err != nil {
		return nil, toMCPClientError(err)
	}
	row, err := s.access.Get(s.scoped, def.CanonicalName, cleanID)
	if err != nil {
		return nil, toMCPClientError(err)
	}
	if entitypolicy.IsCompanyScoped(def.CanonicalName) && conv.AsString(row["company_id"]) != s.companyID {
		return nil, &erpcontract.ClientError{Status: 404, Message: "record not found"}
	}
	return &erpcontract.ERPEntityRecordResult{
		Entity:    def.CanonicalName,
		TenantID:  s.ws.TenantID,
		CompanyID: s.companyID,
		Record:    stripMCPSecrets(row),
	}, nil
}

// CreateWorkspaceRecord creates a record through ERP's generic entityaccess
// service (RBAC, field stripping, lifecycle guards, hooks, validation, audit).
func (r *Runtime) CreateWorkspaceRecord(ctx context.Context, profileID, verifiedEmail string, params erpcontract.ERPEntityWriteParams) (*erpcontract.ERPEntityRecordResult, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, params.TenantID, params.CompanyID, false)
	if err != nil {
		return nil, err
	}
	def, _, err := r.resolveERPEntityDef(ctx, s, params.Entity)
	if err != nil {
		return nil, err
	}
	if isMCPEntityReadOnly(def) {
		return nil, &erpcontract.ClientError{Status: 403, Message: def.CanonicalName + " is read-only via MCP"}
	}
	if err := entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionCreate); err != nil {
		return nil, toMCPClientError(err)
	}
	if len(params.Data) == 0 {
		return nil, &erpcontract.ClientError{Status: 400, Message: "data must be a nonempty object"}
	}
	if hasInternalKeys(params.Data) {
		return nil, &erpcontract.ClientError{Status: 400, Message: "internal keys starting with __ are not allowed"}
	}
	payload := maps.Clone(params.Data)
	delete(payload, "tenant_id")
	delete(payload, "company_id")
	created, err := s.access.Create(s.scoped, def.CanonicalName, payload)
	if err != nil {
		return nil, toMCPClientError(err)
	}
	return &erpcontract.ERPEntityRecordResult{
		Entity:    def.CanonicalName,
		TenantID:  s.ws.TenantID,
		CompanyID: s.companyID,
		Record:    stripMCPSecrets(created),
	}, nil
}

// UpdateWorkspaceRecord patches an existing ERP record through entityaccess
// (no hard deletes, row locking, lifecycle guards, hooks, validation, audit).
func (r *Runtime) UpdateWorkspaceRecord(ctx context.Context, profileID, verifiedEmail string, params erpcontract.ERPEntityWriteParams) (*erpcontract.ERPEntityRecordResult, error) {
	s, err := r.openERPEntitySession(ctx, profileID, verifiedEmail, params.TenantID, params.CompanyID, false)
	if err != nil {
		return nil, err
	}
	def, _, err := r.resolveERPEntityDef(ctx, s, params.Entity)
	if err != nil {
		return nil, err
	}
	if isMCPEntityReadOnly(def) {
		return nil, &erpcontract.ClientError{Status: 403, Message: def.CanonicalName + " is read-only via MCP"}
	}
	if err := entityaccess.Authorize(s.scoped, s.auth, def.CanonicalName, plugincaps.ActionEdit); err != nil {
		return nil, toMCPClientError(err)
	}
	cleanID, err := entityid.ValidateParam("id", strings.TrimSpace(params.ID))
	if err != nil {
		return nil, toMCPClientError(err)
	}
	if len(params.Data) == 0 {
		return nil, &erpcontract.ClientError{Status: 400, Message: "data must be a nonempty object"}
	}
	if hasInternalKeys(params.Data) {
		return nil, &erpcontract.ClientError{Status: 400, Message: "internal keys starting with __ are not allowed"}
	}
	patch := maps.Clone(params.Data)
	delete(patch, "id")
	delete(patch, "tenant_id")
	delete(patch, "company_id")
	if entitypolicy.IsCompanyScoped(def.CanonicalName) {
		existing, err := s.access.Get(s.scoped, def.CanonicalName, cleanID)
		if err != nil {
			return nil, toMCPClientError(err)
		}
		if conv.AsString(existing["company_id"]) != s.companyID {
			return nil, &erpcontract.ClientError{Status: 404, Message: "record not found"}
		}
	}
	updated, err := s.access.Update(s.scoped, def.CanonicalName, cleanID, patch)
	if err != nil {
		return nil, toMCPClientError(err)
	}
	return &erpcontract.ERPEntityRecordResult{
		Entity:    def.CanonicalName,
		TenantID:  s.ws.TenantID,
		CompanyID: s.companyID,
		Record:    stripMCPSecrets(updated),
	}, nil
}

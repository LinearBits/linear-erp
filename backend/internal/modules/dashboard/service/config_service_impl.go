package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// dashboardSafeEntities is the allow-list of entities a dashboard widget may
// query. It deliberately excludes sensitive entities (Employee, Payment, User,
// etc.) so that a holder of report:view cannot read PII/financial rows through
// the generic widget query path. Each request is additionally gated by a
// per-entity CheckPermission(entity, view).
var dashboardSafeEntities = map[string]bool{
	"Sale":          true,
	"SaleItem":      true,
	"Invoice":       true,
	"Product":       true,
	"Customer":      true,
	"Vendor":        true,
	"Category":      true,
	"Brand":         true,
	"StockLevel":    true,
	"PurchaseOrder": true,
	"JournalEntry":  true,
}

// authorizeWidgetEntity verifies the entity is dashboard-safe and that the
// caller holds view permission on it, closing the per-entity RBAC bypass in the
// widget query path.
func (s *DefaultConfigService) authorizeWidgetEntity(ctx context.Context, entity string) error {
	if !dashboardSafeEntities[entity] {
		return apperr.Forbidden(fmt.Sprintf("entity %q is not allowed for dashboard widgets", entity))
	}
	return plugincaps.CheckEntityPermission(ctx, s.auth, entity, plugincaps.ActionView)
}

// DefaultConfigService implements tenant dashboard configuration persistence.
type DefaultConfigService struct {
	deps        pluginkit.ServiceDeps
	svc         types.Service
	crudPort    plugincaps.CRUDPort
	reportsPort plugincaps.ReportsGenerationPort
	auth        plugincaps.AuthorizationPort
	repo        *repository.Repository
	// metrics reads the revenue series from the modules owning the rows.
	metrics *repository.PortReader
	// columnTypes reads an entity's columns; the repository's when nil.
	columnTypes func(ctx context.Context, entity string) (map[string]repository.EntityColumn, error)
}

var platformWidgetTypes = loadPlatformWidgetTypes()

func NewConfigService(deps pluginkit.ServiceDeps, svc types.Service) types.ConfigService {
	return &DefaultConfigService{
		deps:        deps,
		svc:         svc,
		crudPort:    deps.CRUD,
		reportsPort: pluginkit.ReportsGenerationFromRegistry(deps.Registry),
		auth:        pluginkit.AuthorizationFromRegistry(deps.Registry),
		repo:        repository.New(deps.DB),
		metrics:     repository.NewPortReader(deps.Registry),
	}
}

func (s *DefaultConfigService) ListWidgetTypes(_ context.Context, req types.ListWidgetTypesRequest) (types.ListWidgetTypesResponse, error) {
	typesList := make([]types.WidgetTypeDTO, len(platformWidgetTypes))
	copy(typesList, platformWidgetTypes)
	if req.ModuleCode != "" {
		filtered := make([]types.WidgetTypeDTO, 0, len(typesList))
		for _, wt := range typesList {
			if wt.ModuleCode == "" || wt.ModuleCode == req.ModuleCode {
				filtered = append(filtered, wt)
			}
		}
		typesList = filtered
	}
	return types.ListWidgetTypesResponse{Types: typesList}, nil
}

func (s *DefaultConfigService) ListDashboardTemplates(ctx context.Context, req types.ListDashboardTemplatesRequest) (types.ListDashboardTemplatesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.ListDashboardTemplates")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ListDashboardTemplatesResponse{}, err
	}
	templates, err := s.repo.ListDashboardTemplates(dashboardPageContext(ctx, req.Page, req.Size), resolved.TenantID, resolved.CompanyID, req.DashboardKey)
	if err != nil {
		return types.ListDashboardTemplatesResponse{}, err
	}
	return types.ListDashboardTemplatesResponse{Templates: templates}, nil
}

func (s *DefaultConfigService) SaveDashboardTemplate(ctx context.Context, req types.SaveDashboardTemplateRequest) (types.SaveDashboardTemplateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.SaveDashboardTemplate")
	defer span.End()
	if req.DashboardKey == "" || req.Label == "" {
		return types.SaveDashboardTemplateResponse{}, apperr.Validation("dashboard_key and label are required")
	}
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.SaveDashboardTemplateResponse{}, err
	}
	id := req.ID
	if id == "" {
		id = uuid.NewString()
	}
	scope := req.Scope
	if scope == "" {
		scope = "tenant"
	}
	layoutJSON, err := marshalOptionalJSON(req.Layout)
	if err != nil {
		return types.SaveDashboardTemplateResponse{}, err
	}
	now := time.Now().UTC()
	if err := s.repo.SaveDashboardTemplate(
		ctx, id, resolved.TenantID, resolved.CompanyID, req.DashboardKey, req.Label,
		scope, req.RoleID, resolved.UserID, req.IsDefault, layoutJSON, now,
	); err != nil {
		return types.SaveDashboardTemplateResponse{}, err
	}
	return types.SaveDashboardTemplateResponse{ID: id}, nil
}

func (s *DefaultConfigService) SaveWidgetInstance(ctx context.Context, req types.SaveWidgetInstanceRequest) (types.SaveWidgetInstanceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.SaveWidgetInstance")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.SaveWidgetInstanceResponse{}, err
	}
	if req.DashboardKey == "" || req.WidgetTypeKey == "" || req.Title == "" {
		return types.SaveWidgetInstanceResponse{}, apperr.Validation("dashboard_key, widget_type_key, and title are required")
	}
	id := req.ID
	if id == "" {
		id = uuid.NewString()
	}
	configJSON, err := json.Marshal(req.Config)
	if err != nil {
		return types.SaveWidgetInstanceResponse{}, err
	}
	drillJSON, err := json.Marshal(req.DrillDown)
	if err != nil {
		return types.SaveWidgetInstanceResponse{}, err
	}
	defaultSize := req.DefaultSize
	if defaultSize == "" {
		defaultSize = "md"
	}
	now := time.Now().UTC()
	if err := s.repo.SaveWidgetInstance(
		ctx, id, resolved.TenantID, resolved.CompanyID, req.DashboardDefinitionID,
		req.DashboardKey, req.WidgetTypeKey, req.Title, configJSON,
		defaultSize, req.DefaultHeight, req.IsVisibleDefault, drillJSON, resolved.UserID, now,
	); err != nil {
		return types.SaveWidgetInstanceResponse{}, err
	}
	return types.SaveWidgetInstanceResponse{ID: id}, nil
}

func (s *DefaultConfigService) DeleteWidgetInstance(ctx context.Context, req types.DeleteWidgetInstanceRequest) (types.DeleteWidgetInstanceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.DeleteWidgetInstance")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.DeleteWidgetInstanceResponse{}, err
	}
	if req.ID == "" {
		return types.DeleteWidgetInstanceResponse{}, apperr.Validation("id is required")
	}
	err = s.repo.DeleteWidgetInstance(ctx, req.ID, resolved.TenantID, resolved.CompanyID)
	return types.DeleteWidgetInstanceResponse{OK: err == nil}, err
}

func (s *DefaultConfigService) ListWidgetInstances(ctx context.Context, req types.ListWidgetInstancesRequest) (types.ListWidgetInstancesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.ListWidgetInstances")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ListWidgetInstancesResponse{}, err
	}
	if resolved.TenantID == "" {
		return types.ListWidgetInstancesResponse{}, apperr.Validation("tenant_id is required")
	}

	instances, err := s.repo.ListWidgetInstances(dashboardPageContext(ctx, req.Page, req.Size), resolved.TenantID, resolved.CompanyID, req.DashboardKey)
	if err != nil {
		return types.ListWidgetInstancesResponse{}, err
	}
	if instances == nil {
		instances = []types.WidgetInstanceDTO{}
	}
	return types.ListWidgetInstancesResponse{Instances: instances}, nil
}

func (s *DefaultConfigService) ResolveDashboardForUser(ctx context.Context, req types.ResolveDashboardRequest) (types.ResolveDashboardResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.ResolveDashboardForUser")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ResolveDashboardResponse{}, err
	}
	if req.DashboardKey == "" {
		return types.ResolveDashboardResponse{}, apperr.Validation("dashboard_key is required")
	}

	// The roles are the session's: a role id named in the request would show
	// another role's dashboard.
	roleIDs := []string{}
	for _, g := range resolved.Grants() {
		if g.RoleID != "" {
			roleIDs = append(roleIDs, g.RoleID)
		}
	}
	instances, err := s.repo.ResolveDashboardForUser(ctx, resolved.TenantID, resolved.CompanyID, req.DashboardKey, roleIDs)
	if err != nil {
		return types.ResolveDashboardResponse{}, err
	}
	return types.ResolveDashboardResponse{Instances: instances}, nil
}

func (s *DefaultConfigService) AssignDashboardToRole(ctx context.Context, req types.AssignDashboardToRoleRequest) (types.AssignDashboardToRoleResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.AssignDashboardToRole")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.AssignDashboardToRoleResponse{}, err
	}
	if req.DashboardKey == "" || req.RoleID == "" {
		return types.AssignDashboardToRoleResponse{}, apperr.Validation("dashboard_key and role_id are required")
	}

	id := req.TemplateID
	if id == "" {
		id = uuid.NewString()
	}

	layoutJSON, err := marshalOptionalJSON(req.Layout)
	if err != nil {
		return types.AssignDashboardToRoleResponse{}, err
	}

	// An empty label keeps an existing template's name (the repository names
	// a new one after the role).
	now := time.Now().UTC()
	if err := s.repo.AssignDashboardToRole(
		ctx, id, resolved.TenantID, resolved.CompanyID, req.DashboardKey, req.Label,
		req.RoleID, resolved.UserID, req.IsDefault, layoutJSON, now,
	); err != nil {
		return types.AssignDashboardToRoleResponse{}, err
	}
	return types.AssignDashboardToRoleResponse{ID: id}, nil
}

func marshalOptionalJSON(v map[string]any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

func dashboardPageContext(ctx context.Context, page, size int) context.Context {
	if page <= 0 && size <= 0 {
		return ctx
	}
	return pagination.WithResolved(ctx, page, size)
}

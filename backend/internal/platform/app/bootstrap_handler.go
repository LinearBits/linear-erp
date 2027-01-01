package app

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-bits/shared/safe"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/backupstatus"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// userCompanies lists the companies a user can work in (the auth users service).
type userCompanies interface {
	GetUserCompanies(ctx context.Context, userID string) ([]authtypes.UserCompanyRecord, error)
}

type bootstrapHandler struct {
	pool    db.Pool
	host    *pluginkit.Host
	enabled pluginkit.EnablementReader
	auth    userCompanies
	// linearBitsSignIn is set when ERP runs embedded in LinearBits, whose
	// accounts are the only way to sign in.
	linearBitsSignIn bool
	// shopBackup is set on a shop's own install, whose administrator is told when
	// the backups have stopped.
	shopBackup *backupstatus.Reader
}

// Sign-in modes the bootstrap context reports as authMode: ERP's own
// passwords, SSO and sessions, or LinearBits accounts.
const (
	authModeERP        = "erp"
	authModeLinearBits = "linearbits"
)

// withLinearBitsSignIn records whether sign-in is managed by LinearBits.
func (h *bootstrapHandler) withLinearBitsSignIn(on bool) *bootstrapHandler {
	h.linearBitsSignIn = on
	return h
}

// withShopBackups turns the backup warning on for a shop's own install. A hosted
// server's backups are its operator's business, not a workspace's.
func (h *bootstrapHandler) withShopBackups(cfg config.Config) *bootstrapHandler {
	if cfg.SingleUnit {
		h.shopBackup = &backupstatus.Reader{DB: h.pool, MaxAge: cfg.BackupMaxAge, Expected: true}
	}
	return h
}

// lateBackup is the backup a workspace administrator must do something about,
// nil while there is nothing to do.
func (h *bootstrapHandler) lateBackup(ctx context.Context) map[string]any {
	if h.shopBackup == nil || !tenant.FromContext(ctx).HasRole(tenant.IsTenantAdminRole) {
		return nil
	}
	status, err := h.shopBackup.Read(tenant.BypassContext(ctx))
	if err != nil {
		logging.LogInfraFailure(ctx, "server.boot.bootstrap_backup_query_failed", "app.bootstrapHandler.lateBackup", "query_backup_runs", err)
		return nil
	}
	if !status.Late {
		return nil
	}
	return map[string]any{"lastGoodAt": status.LastGoodAt, "limitHours": status.LimitHours, "lastError": status.LastError}
}

// authMode tells the shell which sign-in tools apply: in "linearbits" mode
// ERP's password, SSO, MFA-policy and session screens configure nothing.
func (h *bootstrapHandler) authMode() string {
	if h != nil && h.linearBitsSignIn {
		return authModeLinearBits
	}
	return authModeERP
}

// bootstrapRoles names every role the session acts under, strongest first; a
// custom role also by its own name, from the person's assignment rows.
func bootstrapRoles(scope tenant.Scope, rows []map[string]any) []map[string]any {
	names := map[string]string{}
	for _, row := range rows {
		if id := convString(row["role_id"]); id != "" {
			names[id] = convString(row["role_name"])
		}
	}
	grants := scope.Grants()
	out := make([]map[string]any, len(grants))
	for i, g := range grants {
		out[i] = map[string]any{"role": g.Role, "baseRoleType": g.Base(), "roleId": g.RoleID, "name": names[g.RoleID], "warehouseIds": g.WarehouseIDs}
	}
	return out
}

func newBootstrapHandler(
	pool db.Pool,
	host *pluginkit.Host,
	enabled pluginkit.EnablementReader,
	auth userCompanies,
) *bootstrapHandler {
	return &bootstrapHandler{pool: pool, host: host, enabled: enabled, auth: auth}
}

type bootstrapPluginSummary struct {
	ID       string `json:"id"`
	Enabled  bool   `json:"enabled"`
	Core     bool   `json:"core"`
	ShopRole string `json:"shopRole"`
}

// handleContext consolidates module + tenant-module + plugin enablement + tenant
// context (roles, tenants, companies) into one round trip.
func (h *bootstrapHandler) handleContext(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.pool == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("bootstrap service unavailable"))
		return
	}
	ctx := r.Context()
	scope := tenant.FromContext(ctx)
	tenantID := tenant.SanitizeID(strings.TrimSpace(scope.TenantID))
	surface := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("surface")))
	isPlatformBootstrap := surface == "platform" && scope.IsPlatformSuperUser()

	// Independent reads run concurrently — loadTenants is the only step that
	// depends on another step's result (userRoleRows), so it runs after the
	// group settles. This turns ~5 sequential DB round trips into 1 (plus
	// the follow-up tenants query), cutting wall time roughly in half.
	subjectIDs := bootstrapRoleSubjectIDs(scope)

	var (
		modules       []map[string]any
		tenantModules []map[string]any
		plugins       []bootstrapPluginSummary
		userRoleRows  []map[string]any
		companies     = []map[string]any{}
		customFields  = customfields.Fields{}
	)

	g, _ := safe.NewErrGroup(ctx)
	g.Go("bootstrap.active_modules", func(gCtx context.Context) error {
		var err error
		modules, err = h.loadActiveModules(gCtx)
		return err
	})
	g.Go("bootstrap.tenant_modules", func(gCtx context.Context) error {
		var err error
		tenantModules, err = h.loadTenantModules(gCtx, tenantID)
		return err
	})
	g.Go("bootstrap.plugins", func(gCtx context.Context) error {
		var err error
		plugins, err = h.loadPluginSummaries(gCtx, tenantID, surface)
		return err
	})
	g.Go("bootstrap.user_roles", func(gCtx context.Context) error {
		var err error
		userRoleRows, err = h.loadUserRoleRows(gCtx, subjectIDs)
		return err
	})
	if !isPlatformBootstrap {
		g.Go("bootstrap.custom_fields", func(gCtx context.Context) error {
			var err error
			customFields, err = h.loadCustomFields(gCtx)
			return err
		})
		g.Go("bootstrap.companies", func(gCtx context.Context) error {
			var err error
			companies, err = h.loadCompanies(gCtx, scope.UserID)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	hasPlatformAdmin := tenant.IsPlatformAdminRole(scope.Role) ||
		hasPlatformAdminUserRole(userRoleRows)
	tenants, err := h.loadTenants(ctx, userRoleRows, hasPlatformAdmin)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	effectivePermissions := platformauth.EffectivePermissions(ctx, scope)
	dataScope := map[string]any{"type": platformauth.ResolveDataScopeTypeForBootstrap(ctx, scope)}

	claims := platformhttp.UserFromContext(ctx)
	permissionRevision := ""
	if claims != nil {
		permissionRevision = platformauth.FormatPermissionRevision(
			platformauth.PermissionRevisionBaseFromClaims(claims),
		)
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"modules":              modules,
		"tenantModules":        tenantModules,
		"plugins":              plugins,
		"userRoleRows":         userRoleRows,
		"tenants":              tenants,
		"companies":            companies,
		"effectivePermissions": effectivePermissions,
		"dataScope":            dataScope,
		"hiddenFields":         platformauth.HiddenFields(ctx),
		"readOnlyFields":       platformauth.ReadOnlyFields(ctx),
		"customFields":         customFields,
		"permissionRevision":   permissionRevision,
		// The role this session acts as in its workspace and company, so a
		// client's role checks read the server's answer, not a copy of it.
		"role":              scope.Role,
		"roles":             bootstrapRoles(scope, userRoleRows),
		"baseRoleType":      scope.BaseRoleType,
		"authMode":          h.authMode(),
		"lateBackup":        h.lateBackup(ctx),
		"companyId":         bootstrapCompanyIDWithFallback(scope, companies),
		"isPlatformOwner":   scope.PlatformOwner || (scope.IsSuperAdmin() && !scope.DelegatedPlatformOperator),
		"isSystemWorkspace": tenant.IsSystemTenant(tenantID),
	})
}

// loadCustomFields reads the company's own fields in use, those the caller sees.
func (h *bootstrapHandler) loadCustomFields(ctx context.Context) (customfields.Fields, error) {
	fields, err := customfields.Load(ctx, h.pool, "")
	if err != nil {
		return nil, apperr.Internal("load custom fields", err)
	}
	return platformauth.VisibleCustomFields(ctx, slices.DeleteFunc(fields, func(f customfields.Field) bool { return f.Retired })), nil
}

// bootstrapCompanyID is the company this session's requests work in: the one
// the request named, else the one its role landed in. A client that named no
// company shows this one as open instead of guessing.
func bootstrapCompanyID(scope tenant.Scope) string {
	return tenant.SanitizeID(strings.TrimSpace(scope.CompanyID))
}

func bootstrapCompanyIDWithFallback(scope tenant.Scope, companies []map[string]any) string {
	if id := bootstrapCompanyID(scope); id != "" {
		return id
	}
	if !scope.PlatformOwner && strings.TrimSpace(scope.ImpersonatorID) == "" {
		return ""
	}
	var fallback string
	for _, row := range companies {
		cid := tenant.SanitizeID(strings.TrimSpace(convString(row["company_id"])))
		if cid == "" {
			continue
		}
		if fallback == "" {
			fallback = cid
		}
		if def, _ := row["is_default"].(bool); def {
			return cid
		}
	}
	return fallback
}

func bootstrapRoleSubjectIDs(scope tenant.Scope) []string {
	return identity.ExpandRoleSubjectIDs(scope.UserID, scope.EmployeeID)
}

func hasPlatformAdminUserRole(rows []map[string]any) bool {
	for _, row := range rows {
		roleType := strings.ToLower(strings.TrimSpace(convString(row["role_type"])))
		if tenant.IsPlatformAdminRole(roleType) {
			return true
		}
	}
	return false
}

func convString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func (h *bootstrapHandler) loadUserRoleRows(ctx context.Context, subjectIDs []string) ([]map[string]any, error) {
	if len(subjectIDs) == 0 {
		return []map[string]any{}, nil
	}
	// Bootstrap must list all tenant memberships for the shell; tenant-scoped RLS on
	// user_roles would return zero rows when JWT tenant_id is empty or mismatched.
	queryCtx := tenant.ContextForOwnRoleRowsLookup(ctx, tenant.FromContext(ctx))
	const q = `SELECT to_jsonb(ur) || jsonb_strip_nulls(jsonb_build_object('role_name', NULLIF(btrim(r.name), '')))
		FROM user_roles ur
		LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL AND (r.tenant_id = ur.tenant_id OR r.tenant_id IS NULL)
		WHERE ur.member_id::text = ANY($1)
		  AND COALESCE(ur.is_active, true) = true
		  AND ur.deleted_at IS NULL
		  AND (ur.status IS NULL OR trim(ur.status) = '' OR lower(trim(ur.status)) = 'active')
		  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
		  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
		ORDER BY ur.created_at DESC`
	rows, err := h.pool.Query(queryCtx, q, subjectIDs)
	if err != nil {
		logging.LogInfraFailure(ctx, "server.boot.bootstrap_roles_query_failed", "app.bootstrapHandler.loadUserRoleRows", "query_user_roles", err)
		return nil, apperr.Internal("load user roles", err)
	}
	defer rows.Close()
	return scanJSONRows(ctx, "app.bootstrapHandler.loadUserRoleRows", "scan_user_roles", rows)
}

// bootstrapTenantColumns are the tenant columns every signed-in caller (cashier
// and portal customer included) receives. It is a list of what is sent, not of
// what is withheld: a column added to tenants later stays private until it is
// named here. The single sign-on issuer, client id, secret and domain list are
// read only by the SSO settings page, behind its own permission.
var bootstrapTenantColumns = []string{
	"id", "name", "code", "host", "logo_url", "industry", "settings", "tags",
	"is_active", "is_sample", "is_system", "archived", "archived_at",
	"subscription_status", "subscription_plan",
	"mfa_enforcement", "oidc_enabled", "oidc_provider_label",
	"version", "created_at", "updated_at", "deleted_at",
}

// bootstrapTenantJSON is the SQL expression building that row from tenants t.
var bootstrapTenantJSON = func() string {
	pairs := make([]string, 0, len(bootstrapTenantColumns))
	for _, col := range bootstrapTenantColumns {
		pairs = append(pairs, "'"+col+"', t."+col)
	}
	return "jsonb_build_object(" + strings.Join(pairs, ", ") + ")"
}()

func (h *bootstrapHandler) loadTenants(
	ctx context.Context,
	userRoleRows []map[string]any,
	hasPlatformAdmin bool,
) ([]map[string]any, error) {
	if hasPlatformAdmin {
		q := `SELECT ` + bootstrapTenantJSON + ` FROM tenants t
			WHERE deleted_at IS NULL AND COALESCE(is_active, true) = true
			ORDER BY name NULLS LAST
			LIMIT 100`
		rows, err := h.pool.Query(ctx, q)
		if err != nil {
			logging.LogInfraFailure(ctx, "server.boot.bootstrap_tenants_query_failed", "app.bootstrapHandler.loadTenants", "query_platform_admin_tenants", err)
			return nil, apperr.Internal("load tenants (platform admin)", err)
		}
		defer rows.Close()
		return scanJSONRows(ctx, "app.bootstrapHandler.loadTenants", "scan_platform_admin_tenants", rows)
	}

	tenantIDs := make([]string, 0)
	seen := make(map[string]struct{})
	for _, row := range userRoleRows {
		id := tenant.SanitizeID(strings.TrimSpace(convString(row["tenant_id"])))
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		tenantIDs = append(tenantIDs, id)
	}
	if len(tenantIDs) == 0 {
		return []map[string]any{}, nil
	}
	q := `SELECT ` + bootstrapTenantJSON + ` FROM tenants t
		WHERE id = ANY($1) AND deleted_at IS NULL`
	rows, err := h.pool.Query(ctx, q, tenantIDs)
	if err != nil {
		logging.LogInfraFailure(ctx, "server.boot.bootstrap_tenants_query_failed", "app.bootstrapHandler.loadTenants", "query_user_tenants", err)
		return nil, apperr.Internal("load tenants", err)
	}
	defer rows.Close()
	return scanJSONRows(ctx, "app.bootstrapHandler.loadTenants", "scan_user_tenants", rows)
}

func (h *bootstrapHandler) loadCompanies(ctx context.Context, userID string) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if scope.ImpersonatorID != "" && scope.TenantID != "" && h.pool != nil {
		return h.loadTenantCompaniesForOperator(ctx, scope.TenantID)
	}
	if h.auth == nil || strings.TrimSpace(userID) == "" {
		return []map[string]any{}, nil
	}
	records, err := h.auth.GetUserCompanies(ctx, userID)
	if err != nil {
		return nil, apperr.ToHTTPError(err)
	}
	out := make([]map[string]any, 0, len(records))
	for _, rec := range records {
		row := map[string]any{
			"company_id":   rec.CompanyID,
			"company_name": rec.CompanyName,
			"code":         rec.Code,
			"currency":     rec.Currency,
			"timezone":     rec.Timezone,
			"role":         rec.Role,
			"is_default":   rec.IsDefault,
			"is_active":    rec.IsActive,
			"archived":     rec.Archived,
			"id":           rec.CompanyID,
			"name":         rec.CompanyName,
		}
		// The companies list shows these; empty ones stay out of the payload.
		for key, value := range map[string]string{
			"legal_name": rec.LegalName, "city": rec.City, "country": rec.Country, "email": rec.Email,
			"phone": rec.Phone, "tax_id": rec.TaxID, "logo_url": rec.LogoURL, "created_at": rec.CreatedAt,
		} {
			if value != "" {
				row[key] = value
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func (h *bootstrapHandler) loadTenantCompaniesForOperator(ctx context.Context, tenantID string) ([]map[string]any, error) {
	const q = `SELECT jsonb_build_object(
		'id', c.id,
		'company_id', c.id,
		'name', c.name,
		'company_name', c.name,
		'code', COALESCE(c.code, ''),
		'currency', COALESCE(c.currency, ''),
		'timezone', COALESCE(c.timezone, ''),
		'role', 'platform_admin',
		'is_default', false,
		'is_active', COALESCE(c.is_active, true),
		'archived', COALESCE(c.archived, false)
	) FROM companies c
	 WHERE c.tenant_id = $1::uuid
	   AND c.deleted_at IS NULL
	   AND COALESCE(c.is_active, true) = true
	   AND NOT COALESCE(c.archived, false)
	 ORDER BY c.name ASC`
	rows, err := h.pool.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperr.Internal("load tenant companies for operator", err)
	}
	defer rows.Close()
	out, err := scanJSONRows(ctx, "app.bootstrapHandler.loadTenantCompaniesForOperator", "scan_companies", rows)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 {
		out[0]["is_default"] = true
	}
	return out, nil
}

func loadActiveModulesSQL() string {
	return `SELECT json_build_object(
		'id', m.id,
		'code', m.code,
		'name', m.name,
		'description', m.description,
		'icon', m.icon,
		'category', m.category,
		'version', m.version,
		'is_active', m.is_active,
		'is_core', m.is_core,
		'display_order', m.display_order,
		'is_system', m.is_system
	) FROM modules m
		WHERE deleted_at IS NULL AND is_active = true
		ORDER BY display_order NULLS LAST, code`
}

func (h *bootstrapHandler) loadActiveModules(ctx context.Context) ([]map[string]any, error) {
	rows, err := h.pool.Query(ctx, loadActiveModulesSQL())
	if err != nil {
		logging.LogInfraFailure(ctx, "server.boot.bootstrap_modules_query_failed", "app.bootstrapHandler.loadActiveModules", "query_active_modules", err)
		return nil, apperr.Internal("load modules", err)
	}
	defer rows.Close()
	return scanJSONRows(ctx, "app.bootstrapHandler.loadActiveModules", "scan_active_modules", rows)
}

func (h *bootstrapHandler) loadTenantModules(ctx context.Context, tenantID string) ([]map[string]any, error) {
	if tenantID == "" {
		return []map[string]any{}, nil
	}
	const q = `SELECT row_to_json(tm) FROM tenant_modules tm
		WHERE tm.tenant_id = $1 AND tm.deleted_at IS NULL
 AND (tm.company_id IS NULL OR tm.company_id = $2)
 AND (tm.company_id IS NOT NULL OR NOT EXISTS (SELECT 1 FROM tenant_modules cm WHERE cm.tenant_id = tm.tenant_id AND cm.module_id = tm.module_id AND cm.company_id = $2 AND cm.deleted_at IS NULL))`
	rows, err := h.pool.Query(ctx, q, tenantID, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.boot.bootstrap_tenant_modules_query_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "app.bootstrapHandler.loadTenantModules"),
			slog.String(logging.FieldFailureStep, "query_tenant_modules"),
			slog.String("tenant_id", tenantID),
		)
		return nil, apperr.Internal("load tenant modules", err)
	}
	defer rows.Close()
	return scanJSONRows(ctx, "app.bootstrapHandler.loadTenantModules", "scan_tenant_modules", rows)
}

// loadPluginSummaries resolves enablement for every manifest with a single
// EnabledPlugins lookup (instead of one Host.IsEnabled call — and therefore
// one cached-reader round trip — per non-core manifest, ~50-80 iterations)
// and joins the result against manifests in memory.
func (h *bootstrapHandler) loadPluginSummaries(ctx context.Context, tenantID, surface string) ([]bootstrapPluginSummary, error) {
	if h.host == nil {
		return nil, nil
	}
	mans := pluginkit.FilterManifestsBySurface(h.host.Manifests(), surface)

	var enabled map[string]bool
	if h.enabled != nil && tenantID != "" {
		var err error
		enabled, err = h.enabled.EnabledPlugins(ctx, tenantID)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "server.boot.bootstrap_plugin_enablement_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "app.bootstrapHandler.loadPluginSummaries"),
				slog.String(logging.FieldFailureStep, "enabled_plugins"),
				slog.String("tenant_id", tenantID),
			)
			return nil, apperr.Internal("plugin enablement", err)
		}
	}

	if h.enabled != nil && tenantID != "" && tenant.FromContext(ctx).CompanyID != "" {
		overrides, err := h.enabled.CompanyEnabledPlugins(ctx, tenantID, tenant.FromContext(ctx).CompanyID)
		if err != nil {
			return nil, apperr.Internal("company module enablement", err)
		}
		enabled = mergeCompanyEnablementOverrides(enabled, overrides)
	}

	isSystem := tenant.IsSystemTenant(tenantID)
	out := make([]bootstrapPluginSummary, 0, len(mans))
	for _, m := range mans {
		out = append(out, bootstrapPluginSummary{
			ID:       m.ID,
			Enabled:  resolvePluginEnabledForTenant(m, enabled, isSystem),
			Core:     pluginkit.IsEssentialShopModule(m),
			ShopRole: pluginkit.ShopRole(m),
		})
	}
	return out, nil
}

func (h *bootstrapHandler) Mount(r chi.Router) {
	r.Get("/context", h.handleContext)
}

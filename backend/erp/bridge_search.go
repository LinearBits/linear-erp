package erp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ERPSearchHit is aliased to shared/erpcontract.
type ERPSearchHit = erpcontract.ERPSearchHit

const (
	maxSearchWorkspaces            = 3
	maxSearchCompaniesPerWorkspace = 3
	defaultERPSearchLim            = 12
	maxERPSearchLim                = 25
)

// SearchWorkspaceEntities searches operational ERP records (customers, sales
// orders, invoices, products, employees, support tickets, and knowledge
// documents) across workspaces the Pad profile is authorized to open.
// When tenantID is non-empty, only that workspace is searched (and only if the
// member has access to it). Queries follow each company role and entity
// visibility policy.
func (r *Runtime) SearchWorkspaceEntities(ctx context.Context, profileID, verifiedEmail, tenantID, query string, limit int) ([]ERPSearchHit, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []ERPSearchHit{}, nil
	}
	q := strings.TrimSpace(query)
	if len(q) < 2 || strings.TrimSpace(verifiedEmail) == "" {
		return []ERPSearchHit{}, nil
	}
	if limit <= 0 {
		limit = defaultERPSearchLim
	}
	if limit > maxERPSearchLim {
		limit = maxERPSearchLim
	}

	workspaces, err := r.ListWorkspacesForProfile(ctx, profileID, verifiedEmail)
	if err != nil {
		return nil, fmt.Errorf("erp search workspaces: %w", err)
	}
	if len(workspaces) == 0 {
		return []ERPSearchHit{}, nil
	}

	targetTenant := strings.TrimSpace(tenantID)
	selected := make([]WorkspaceSummary, 0, maxSearchWorkspaces)
	if targetTenant != "" {
		for _, ws := range workspaces {
			if ws.TenantID == targetTenant {
				selected = append(selected, ws)
				break
			}
		}
		if len(selected) == 0 {
			return []ERPSearchHit{}, nil
		}
	} else {
		// Prefer organization workspaces first, then personal workspaces.
		for _, ws := range workspaces {
			if ws.TenantType != "personal" {
				selected = append(selected, ws)
				if len(selected) >= maxSearchWorkspaces {
					break
				}
			}
		}
		if len(selected) < maxSearchWorkspaces {
			for _, ws := range workspaces {
				if ws.TenantType == "personal" {
					selected = append(selected, ws)
					if len(selected) >= maxSearchWorkspaces {
						break
					}
				}
			}
		}
	}

	perWorkspace := limit
	if len(selected) > 1 {
		perWorkspace = (limit + len(selected) - 1) / len(selected)
		if perWorkspace < 6 {
			perWorkspace = 6
		}
	}

	hits := make([]ERPSearchHit, 0, limit)
	for _, ws := range selected {
		if ctx.Err() != nil || len(hits) >= limit {
			break
		}
		remaining := limit - len(hits)
		wsLimit := min(perWorkspace, remaining)
		wsHits, err := r.searchSingleWorkspace(ctx, ws, profileID, verifiedEmail, q, wsLimit)
		if err != nil {
			return nil, err
		}
		hits = append(hits, wsHits...)
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Title < hits[j].Title
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

type erpSearchEntity struct {
	name, module, kind, route     string
	match, title, subtitle, exact []string
	matchScore, exactScore        float64
}

var erpSearchEntities = []erpSearchEntity{
	{name: "Customer", module: "customers", kind: "erp_customer", route: "/erp/crm/customers/",
		match: []string{"full_name", "email", "customer_code"}, title: []string{"full_name", "email", "customer_code"},
		subtitle: []string{"customer_code", "email", "status"}, exact: []string{"full_name", "customer_code"}, matchScore: 0.72, exactScore: 0.95},
	{name: "SalesOrder", module: "sales", kind: "erp_order", route: "/erp/sales/orders/",
		match: []string{"order_number", "customer_name"}, title: []string{"order_number"},
		subtitle: []string{"customer_name", "status"}, exact: []string{"order_number"}, matchScore: 0.70, exactScore: 0.96},
	{name: "Invoice", module: "finance", kind: "erp_invoice", route: "/erp/finance/invoices/",
		match: []string{"invoice_number"}, title: []string{"invoice_number"},
		subtitle: []string{"invoice_type", "status"}, exact: []string{"invoice_number"}, matchScore: 0.70, exactScore: 0.96},
	{name: "Product", module: "catalog", kind: "erp_product", route: "/erp/inventory/products/",
		match: []string{"name", "sku", "barcode"}, title: []string{"name", "sku"},
		subtitle: []string{"sku", "barcode"}, exact: []string{"sku", "name"}, matchScore: 0.71, exactScore: 0.95},
	{name: "Employee", module: "hr", kind: "erp_employee", route: "/erp/hr/employees/",
		match: []string{"full_name", "first_name", "last_name", "email", "employee_number"}, title: []string{"full_name", "first_name", "last_name", "email"},
		subtitle: []string{"employee_number", "email", "employment_status"}, exact: []string{"full_name", "employee_number"}, matchScore: 0.69, exactScore: 0.94},
	{name: "Ticket", module: "tickets", kind: "erp_ticket", route: "/erp/support/tickets/",
		match: []string{"subject", "reference", "description"}, title: []string{"subject", "reference"},
		subtitle: []string{"reference", "status", "priority"}, exact: []string{"reference"}, matchScore: 0.68, exactScore: 0.94},
	{name: "Document", module: "knowledge", kind: "erp_document", route: "/erp/knowledge/documents/",
		match: []string{"title", "summary", "category"}, title: []string{"title", "slug"},
		subtitle: []string{"category", "doc_kind", "status"}, exact: []string{"title"}, matchScore: 0.67, exactScore: 0.92},
}

// selectSearchCompanies caps companies searched per workspace and prioritizes
// the workspace's active/default company first.
func selectSearchCompanies(ws WorkspaceSummary, maxCompanies int) []string {
	if maxCompanies <= 0 {
		maxCompanies = maxSearchCompaniesPerWorkspace
	}
	if len(ws.Companies) == 0 {
		if id := strings.TrimSpace(ws.DefaultCompanyID); id != "" {
			return []string{id}
		}
		return []string{""}
	}
	out := make([]string, 0, min(len(ws.Companies), maxCompanies))
	seen := make(map[string]struct{}, maxCompanies)
	defaultID := strings.TrimSpace(ws.DefaultCompanyID)
	if defaultID != "" {
		for _, company := range ws.Companies {
			if company.ID == defaultID {
				seen[defaultID] = struct{}{}
				out = append(out, defaultID)
				break
			}
		}
	}
	for _, company := range ws.Companies {
		if len(out) >= maxCompanies {
			break
		}
		if company.ID == "" {
			continue
		}
		if _, dup := seen[company.ID]; dup {
			continue
		}
		seen[company.ID] = struct{}{}
		out = append(out, company.ID)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (r *Runtime) resolveWorkspaceSearchTargets(ctx context.Context, ws WorkspaceSummary, registry *crud.ServiceRegistry) []erpSearchEntity {
	// Resolve enabled modules once per workspace: trust preloaded EnabledModules
	// first and fall back to pluginOn (memoized per module) when not listed.
	preloaded := make(map[string]bool, len(ws.EnabledModules))
	for _, mod := range ws.EnabledModules {
		if code := strings.ToLower(strings.TrimSpace(mod)); code != "" {
			preloaded[code] = true
		}
	}
	moduleAllowed := make(map[string]bool, len(erpSearchEntities))
	var targets []erpSearchEntity
	for _, entity := range erpSearchEntities {
		if registry.Get(entity.name) == nil {
			continue
		}
		allowed, resolved := moduleAllowed[entity.module]
		if !resolved {
			if preloaded[entity.module] {
				allowed = true
			} else {
				allowed = r.pluginOn(ctx, ws.TenantID, entity.module)
			}
			moduleAllowed[entity.module] = allowed
		}
		if allowed {
			targets = append(targets, entity)
		}
	}
	return targets
}

func (r *Runtime) searchSingleWorkspace(ctx context.Context, ws WorkspaceSummary, profileID, email, query string, limit int) ([]ERPSearchHit, error) {
	services := r.app.ModuleServices()
	if services == nil || services.Deps.CRUD == nil || services.CRUDRegistry == nil || limit <= 0 {
		return nil, nil
	}
	if err := r.checkHostAccess(ctx, ws.TenantID, ws.ERPUserID); err != nil {
		var refused *ClientError
		if errors.As(err, &refused) {
			return nil, nil
		}
		return nil, err
	}
	targets := r.resolveWorkspaceSearchTargets(ctx, ws, services.CRUDRegistry)
	if len(targets) == 0 {
		return nil, nil
	}
	auth := pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)
	repo := services.Deps.CRUD
	access := entityaccess.New(repo, services.Deps.TxMgr, auth, nil)

	companyIDs := selectSearchCompanies(ws, maxSearchCompaniesPerWorkspace)

	hits := make([]ERPSearchHit, 0, limit)
	type hitKey struct{ kind, id, company string }
	seen := make(map[hitKey]struct{})
	for _, companyID := range companyIDs {
		if ctx.Err() != nil || len(hits) >= limit {
			break
		}
		cl, err := r.resolveTenantSessionClaims(ctx, profileID, email, ws.TenantID, companyID, erpcontract.SignInFrom(ctx).At)
		if err != nil {
			if apperr.IsForbidden(err) || apperr.IsNotFound(err) {
				continue
			}
			return nil, fmt.Errorf("resolve ERP search company: %w", err)
		}
		scoped := plugincaps.WithSilentPermissionCheck(memberScope(ctx, cl))
		for _, target := range targets {
			if ctx.Err() != nil || len(hits) >= limit {
				break
			}
			remaining := limit - len(hits)
			entityHits, err := target.search(scoped, repo, auth, access, ws, cl.CompanyID, query, remaining)
			if err != nil {
				return nil, err
			}
			for _, hit := range entityHits {
				key := hitKey{hit.Kind, hit.ID, hit.CompanyID}
				if _, exists := seen[key]; hit.ID == "" || exists {
					continue
				}
				seen[key] = struct{}{}
				hits = append(hits, hit)
				if len(hits) >= limit {
					break
				}
			}
		}
	}
	return hits, nil
}

func (entity erpSearchEntity) search(ctx context.Context, repo plugincaps.CRUDPort, auth plugincaps.AuthorizationPort, access *entityaccess.Service, ws WorkspaceSummary, companyID, query string, limit int) ([]ERPSearchHit, error) {
	if err := entityaccess.Authorize(ctx, auth, entity.name, plugincaps.ActionView); err != nil {
		return nil, nil
	}
	filters, err := access.ScopeFilters(ctx, entity.name, nil)
	if err != nil {
		return nil, fmt.Errorf("scope ERP search for %s: %w", entity.name, err)
	}
	companyScoped := entitypolicy.IsCompanyScoped(entity.name)
	if companyScoped {
		filters["company_id"] = companyID
	}
	fields := slices.Concat([]string{"id", "company_id"}, entity.title, entity.subtitle, entity.exact, access.ScopeColumns(ctx, entity.name))
	if entity.name == "Ticket" {
		fields = append(fields, "voided")
	}
	slices.Sort(fields)
	filters["__fields"] = slices.Compact(fields)
	rows, err := repo.QueryEntityData(ctx, entity.name, plugincaps.QueryPageParams{
		Query: query, SearchFields: platformauth.ReadableSearchFields(ctx, entity.name, entity.match),
		Filters: filters, Limit: int32(limit), Sort: "-updated_at",
	})
	if err != nil {
		return nil, fmt.Errorf("search ERP %s: %w", entity.name, err)
	}
	hits := make([]ERPSearchHit, 0, len(rows))
	for _, row := range rows {
		if companyScoped && conv.AsString(row["company_id"]) != companyID || !access.InScope(ctx, entity.name, row) {
			continue
		}
		if entity.name == "Ticket" && conv.ToBool(row["voided"]) {
			continue
		}
		visible := access.Readable(ctx, entity.name, row)
		hits = append(hits, entity.hit(ws, visible, query))
	}
	return hits, nil
}

func (e erpSearchEntity) hit(ws WorkspaceSummary, row map[string]any, query string) ERPSearchHit {
	id := conv.AsString(row["id"])
	title := conv.FirstString(row, e.title...)
	if e.name == "Employee" && conv.AsString(row["full_name"]) == "" {
		if name := strings.TrimSpace(conv.AsString(row["first_name"]) + " " + conv.AsString(row["last_name"])); name != "" {
			title = name
		}
	}
	if title == "" {
		title = id
	}
	subtitle := make([]string, 0, len(e.subtitle))
	for _, field := range e.subtitle {
		if value := strings.TrimSpace(conv.AsString(row[field])); value != "" {
			subtitle = append(subtitle, value)
		}
	}
	score := e.matchScore
	if slices.ContainsFunc(e.exact, func(field string) bool { return strings.EqualFold(conv.AsString(row[field]), query) }) {
		score = e.exactScore
	}
	return ERPSearchHit{
		Kind: e.kind, ID: id, Title: title, Subtitle: strings.Join(subtitle, " · "),
		TenantID: ws.TenantID, TenantName: ws.TenantName, CompanyID: conv.AsString(row["company_id"]),
		URL: e.route + url.PathEscape(id), Score: score,
	}
}

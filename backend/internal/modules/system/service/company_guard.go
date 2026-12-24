package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultimage"
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// newCompanyService is the Company CRUD service. provision, when set, runs in
// the create transaction and sets the new company up (see provisionCompany).
func newCompanyService(deps pluginkit.ServiceDeps, provision crud.Hook) *crud.CompositeService {
	var authz plugincaps.AuthorizationPort
	if deps.Registry != nil {
		authz = pluginkit.AuthorizationFromRegistry(deps.Registry)
	}
	cfg := crud.EntityConfigFor("Company", "system")
	cfg.AfterCreate = func(ctx context.Context, data map[string]any) error {
		if data["is_active"] != false {
			if err := admitCompany(ctx, deps.Registry, conv.AsString(data["id"])); err != nil {
				return err
			}
		}
		if provision == nil {
			return nil
		}
		return provision(ctx, data)
	}
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := requireCompanyCreateAccess(ctx); err != nil {
			return err
		}
		return normalizeCompany(data, true)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := requireCompanyWriteAccess(ctx, id); err != nil {
			return err
		}
		if err := normalizeCompany(data, false); err != nil {
			return err
		}
		if active, ok := data["is_active"].(bool); ok {
			if !active {
				if err := requireCompanyCreateAccess(ctx); err != nil {
					return apperr.Forbidden("only the workspace owner can archive a company")
				}
				if err := refuseDeactivatingActiveCompany(ctx, deps.CRUD, id); err != nil {
					return err
				}
			} else if err := admitReactivatedCompany(ctx, deps, id); err != nil {
				return err
			}
			invalidateCompanyAccessAfterCommit(ctx, authz)
		}
		return refuseCurrencyChangeAfterPosting(ctx, deps.CRUD, id, data)
	}
	cfg.BeforeDelete = func(ctx context.Context, id string) error {
		if err := requireCompanyCreateAccess(ctx); err != nil {
			return apperr.Forbidden("only the workspace owner can delete a company")
		}
		if err := refuseClosingCompanyInUse(ctx, deps.CRUD, id); err != nil {
			return err
		}
		invalidateCompanyAccessAfterCommit(ctx, authz)
		return nil
	}
	// Archive and restore skip NormalizeUpdate; this runs in their transaction,
	// so a refusal undoes the write.
	cfg.AfterLifecycle = func(ctx context.Context, id, action string, row map[string]any) error {
		if err := requireCompanyCreateAccess(ctx); err != nil {
			return apperr.Forbidden("only the workspace owner can archive or restore a company")
		}
		if action == crud.LifecycleArchive {
			if err := refuseClosingCompanyInUse(ctx, deps.CRUD, id); err != nil {
				return err
			}
		}
		if action == crud.LifecycleRestore && row["is_active"] != false {
			if err := admitCompany(ctx, deps.Registry, id); err != nil {
				return err
			}
		}
		invalidateCompanyAccessAfterCommit(ctx, authz)
		return nil
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

// requireCompanyCreateAccess keeps adding a company to the workspace owner's
// tenant-wide administrators. company_admin holds every action on its own
// company, and creating a sibling would make it that company's admin too.
// Calls without a user are the platform's own (provisioning, seeding).
func requireCompanyCreateAccess(ctx context.Context) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || tenant.IsTenantAdminRole(scope.Role) || scope.IsPlatformSuperUser() {
		return nil
	}
	return apperr.Forbidden("only the workspace owner can add a company")
}

// admitCompany refuses opening the company id when the workspace's plan covers
// no more companies, or not the people and tills that come back with it.
func admitCompany(ctx context.Context, registry pluginkit.ServiceRegistry, id string) error {
	tills, err := tillCounter(ctx, registry)
	if err != nil {
		return err
	}
	return entitlements.AdmitCompany(ctx, tenant.FromContext(ctx).TenantID, id, tills)
}

// admitReactivatedCompany applies admitCompany when an update switches on a
// company that is off now.
func admitReactivatedCompany(ctx context.Context, deps pluginkit.ServiceDeps, id string) error {
	if deps.CRUD == nil {
		return nil
	}
	current, err := deps.CRUD.Get(ctx, "Company", id)
	if err != nil {
		return err
	}
	if current["is_active"] != false || conv.ToBool(current["archived"]) {
		return nil
	}
	return admitCompany(ctx, deps.Registry, id)
}

// tillCounter is the point of sale's count of tills, nil without it.
func tillCounter(ctx context.Context, registry pluginkit.ServiceRegistry) (entitlements.TillCounter, error) {
	tills, ok, err := pluginkit.ResolveOptional(ctx, registry, pluginkit.POSProvisioningCapability)
	if err != nil || !ok {
		return nil, err
	}
	return tills, nil
}

// refuseDeactivatingActiveCompany applies refuseClosingCompanyInUse when an
// update switches off a company that is active now; saving a company that is
// already inactive with is_active false changes nothing.
func refuseDeactivatingActiveCompany(ctx context.Context, repo plugincaps.CRUDPort, id string) error {
	if repo == nil {
		return nil
	}
	current, err := repo.Get(ctx, "Company", id)
	if err != nil {
		return err
	}
	if active, ok := current["is_active"].(bool); ok && !active {
		return nil
	}
	return refuseClosingCompanyInUse(ctx, repo, id)
}

// refuseClosingCompanyInUse stops archiving, switching off or deleting a
// company that is the workspace's last open one (nobody could sign in to
// restore it) or that still has an open till (its drawer would never be
// counted, and its cashier would keep selling into a closed company).
func refuseClosingCompanyInUse(ctx context.Context, repo plugincaps.CRUDPort, id string) error {
	if repo == nil {
		return nil
	}
	others, err := repo.Count(ctx, "Company", map[string]any{
		"id": map[string]any{"$ne": id}, "is_active": true, "archived": false,
	})
	if err != nil {
		return err
	}
	if others == 0 {
		return apperr.Conflict("this is the workspace's last active company; add or restore another company first")
	}
	scope := tenant.FromContext(ctx)
	scope.CompanyID = id
	open, err := repo.Count(tenant.WithScope(ctx, scope), "CashierSession", map[string]any{"company_id": id, "status": "open"})
	if err != nil {
		return err
	}
	if open > 0 {
		return apperr.Conflict(fmt.Sprintf("this company has %d open till session(s); close them first", open))
	}
	return nil
}

// invalidateCompanyAccessAfterCommit drops every replica's cached company
// access decisions once the company's new state is visible, so members stop
// (or resume) working in it at once rather than after the cache TTL.
func invalidateCompanyAccessAfterCommit(ctx context.Context, authz plugincaps.AuthorizationPort) {
	publish := func(ctx context.Context) { plugincaps.PublishRBACPolicyInvalidation(ctx, authz, "") }
	if db.AfterCommit(ctx, func() { publish(db.ContextWithTx(ctx, nil)) }) {
		return
	}
	publish(ctx)
}

// requireCompanyWriteAccess lets a user change or delete only the company they
// are working in, unless they own the workspace. Company rows are pinned to
// the tenant alone, so without it the admin of one company could rename,
// switch off or delete a sibling company of the same workspace. Calls without
// a user are the platform's own (jobs, provisioning).
func requireCompanyWriteAccess(ctx context.Context, id string) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	if id != "" && id == scope.CompanyID {
		return nil
	}
	return apperr.Forbidden("only the workspace owner can change a company other than the one you are working in")
}

// postedDocumentEntities carry amounts in the company's base currency; once
// one exists the currency is fixed, or every posted figure would read as the
// new currency.
var postedDocumentEntities = []string{"JournalEntry", "Invoice", "Sale", "PurchaseOrder", "SalesOrder", "PayrollRun"}

// refuseCurrencyChangeAfterPosting keeps the base currency of a company that
// has posted documents.
func refuseCurrencyChangeAfterPosting(ctx context.Context, repo plugincaps.CRUDPort, id string, data map[string]any) error {
	next, ok := data["currency"]
	if !ok || repo == nil {
		return nil
	}
	current, err := repo.Get(ctx, "Company", id)
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(conv.AsString(current["currency"])), conv.AsString(next)) {
		return nil
	}
	// Counted as the company being edited: the repository scopes every read
	// to the caller's active company, so an owner working in a new, empty
	// company could otherwise change the currency of one that has postings.
	scope := tenant.FromContext(ctx)
	scope.CompanyID = id
	ctx = tenant.WithScope(ctx, scope)
	for _, entity := range postedDocumentEntities {
		n, err := repo.Count(ctx, entity, map[string]any{"company_id": id})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Validation("the base currency cannot change once sales, orders, invoices, payroll runs or journal entries exist")
		}
	}
	return nil
}

func normalizeCompany(data map[string]any, create bool) error {
	if _, ok := data["status"]; ok {
		return apperr.Validation("a company is active through is_active and does not store status")
	}
	if _, ok := data["is_system"]; ok {
		return apperr.Forbidden("a company cannot be marked system")
	}
	if _, ok := data["is_sample"]; ok {
		return apperr.Forbidden("a company cannot be marked sample")
	}
	if !create {
		if _, ok := data["tenant_id"]; ok {
			return apperr.Forbidden("a company cannot move to another tenant")
		}
	}
	if err := normalizeCompanyName(data, create); err != nil {
		return err
	}
	if create {
		applyCompanyCountryDefaults(data)
	}
	if err := normalizeCompanyCurrency(data, create); err != nil {
		return err
	}
	if err := normalizeCompanyTimezone(data); err != nil {
		return err
	}
	if err := normalizeCompanyLogo(data); err != nil {
		return err
	}
	if err := normalizeCompanyEmail(data); err != nil {
		return err
	}
	if err := normalizeCompanyTaxID(data); err != nil {
		return err
	}
	if err := normalizeCompanyActive(data, create); err != nil {
		return err
	}
	if err := normalizeCompanySettings(data); err != nil {
		return err
	}
	if err := normalizeCompanyMonth(data, "fiscal_year_start"); err != nil {
		return err
	}
	if err := normalizeCompanyAgeDays(data); err != nil {
		return err
	}
	return normalizeCompanyBool(data, "prices_include_tax")
}

// applyCompanyCountryDefaults fills a new company's currency, time zone and
// tax-inclusive pricing from its country when the form left them out, so a
// company in Egypt starts in EGP on Cairo time with VAT-inclusive prices.
func applyCompanyCountryDefaults(data map[string]any) {
	d, ok := countrydefaults.Lookup(conv.AsString(data["country"]))
	if !ok {
		return
	}
	if strings.TrimSpace(conv.AsString(data["currency"])) == "" {
		data["currency"] = d.Currency
	}
	if strings.TrimSpace(conv.AsString(data["timezone"])) == "" {
		data["timezone"] = d.Timezone
	}
	if _, set := data["prices_include_tax"]; !set {
		data["prices_include_tax"] = d.PricesIncludeTax
	}
}

// maxCompanyNameRunes keeps a company name printable on receipts and in the
// workspace header.
const maxCompanyNameRunes = 200

func normalizeCompanyName(data map[string]any, create bool) error {
	raw, ok := data["name"]
	if !ok {
		if create {
			return apperr.Validation("a company needs a name")
		}
		return nil
	}
	name := strings.TrimSpace(conv.AsString(raw))
	if name == "" {
		return apperr.Validation("a company needs a name")
	}
	if utf8.RuneCountInString(name) > maxCompanyNameRunes {
		return apperr.Validation(fmt.Sprintf("a company name is at most %d characters", maxCompanyNameRunes))
	}
	data["name"] = name
	return nil
}

func normalizeCompanyCurrency(data map[string]any, create bool) error {
	raw, ok := data["currency"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			return apperr.Validation("a company needs a currency")
		}
		if ok {
			return apperr.Validation("a company currency is a three-letter code")
		}
		return nil
	}
	code := strings.ToUpper(strings.TrimSpace(conv.AsString(raw)))
	if len(code) != 3 || !isASCIIAlpha(code) {
		return apperr.Validation("a company currency is a three-letter code")
	}
	data["currency"] = code
	return nil
}

// normalizeCompanyTimezone refuses a time zone the clock cannot load: the
// till, attendance and document dates all run on it.
func normalizeCompanyTimezone(data map[string]any) error {
	raw, ok := data["timezone"]
	if !ok {
		return nil
	}
	name := strings.TrimSpace(conv.AsString(raw))
	if name == "" {
		return apperr.Validation("a company needs a time zone")
	}
	if _, err := time.LoadLocation(name); err != nil || strings.EqualFold(name, "Local") {
		return apperr.Validation(fmt.Sprintf("%q is not a time zone", name))
	}
	data["timezone"] = name
	return nil
}

// normalizeCompanyLogo accepts an uploaded image (absolute http(s) URL or a
// same-origin path) or a built-in logo ("default:logo/…"); a blank one clears
// it. The logo is printed in receipts and documents as an image source, so a
// javascript: or data: URL is refused.
func normalizeCompanyLogo(data map[string]any) error {
	raw, ok := data["logo_url"]
	if !ok || raw == nil {
		return nil
	}
	logo := strings.TrimSpace(conv.AsString(raw))
	if logo == "" {
		data["logo_url"] = nil
		return nil
	}
	if len(logo) > 2048 || strings.ContainsFunc(logo, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return apperr.Validation("the company logo must be an uploaded image")
	}
	lower := strings.ToLower(logo)
	switch {
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
	case strings.HasPrefix(logo, "/") && !strings.HasPrefix(logo, "//") && !strings.Contains(logo, `\`):
	case defaultimage.Valid(logo):
	default:
		return apperr.Validation("the company logo must be an uploaded image")
	}
	data["logo_url"] = logo
	return nil
}

// normalizeCompanyEmail stores the company email trimmed and lower-case, a
// blank one as null, and refuses one that is not an address.
func normalizeCompanyEmail(data map[string]any) error {
	raw, ok := data["email"]
	if !ok || raw == nil {
		return nil
	}
	email := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if email == "" {
		data["email"] = nil
		return nil
	}
	if err := validation.Email("company email", email); err != nil {
		return err
	}
	data["email"] = email
	return nil
}

// normalizeCompanyTaxID stores the tax registration number printed on
// documents trimmed, a blank one as null, and refuses an implausibly long one.
func normalizeCompanyTaxID(data map[string]any) error {
	raw, ok := data["tax_id"]
	if !ok || raw == nil {
		return nil
	}
	taxID := strings.TrimSpace(conv.AsString(raw))
	if taxID == "" {
		data["tax_id"] = nil
		return nil
	}
	if utf8.RuneCountInString(taxID) > 50 {
		return apperr.Validation("a company tax registration number is at most 50 characters")
	}
	data["tax_id"] = taxID
	return nil
}

func isASCIIAlpha(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func normalizeCompanyActive(data map[string]any, create bool) error {
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	// A company born closed skips every check closing one runs (open tills,
	// the last active company) and gets no till, stock or books it can use.
	if create && !active {
		return apperr.Validation("a new company starts active; archive it once it exists").
			WithDetails(map[string]any{"field": "is_active"})
	}
	data["is_active"] = active
	return nil
}

func normalizeCompanySettings(data map[string]any) error {
	raw, ok := data["settings"]
	if !ok || raw == nil {
		return nil
	}
	settings, ok := raw.(map[string]any)
	if !ok {
		return apperr.Validation("company settings must be an object")
	}
	if err := financesettings.Validate(settings); err != nil {
		return apperr.Validation(err.Error())
	}
	return nil
}

func normalizeCompanyMonth(data map[string]any, field string) error {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	// A company is provisioned without a fiscal year start, and a client that
	// sends the stored record back includes the null: it is not a month to set.
	if raw == nil {
		delete(data, field)
		return nil
	}
	month, ok := conv.AsWholeInt(raw)
	if !ok || month < 1 || month > 12 {
		return apperr.Validation("fiscal year start is a month from 1 to 12")
	}
	data[field] = month
	return nil
}

func normalizeCompanyAgeDays(data map[string]any) error {
	raw, ok := data["fx_rate_max_age_days"]
	if !ok {
		return nil
	}
	days, ok := conv.AsWholeInt(raw)
	if !ok || days < 1 || days > 366 {
		return apperr.Validation("exchange rate age is a number of days from 1 to 366")
	}
	data["fx_rate_max_age_days"] = days
	return nil
}

func normalizeCompanyBool(data map[string]any, field string) error {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	value, ok := raw.(bool)
	if !ok {
		return apperr.Validation(field + " must be true or false")
	}
	data[field] = value
	return nil
}

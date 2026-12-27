package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type DefaultService struct {
	*crud.CompositeService
	repo    types.Repository
	rules   *crud.BaseService[types.TaxRule]
	entries *crud.BaseService[taxEntry]
}

const taxEntryPageSize int32 = 200

func NewService(deps pluginkit.ServiceDeps, repo types.Repository) types.Service {

	// Zone and rule edits go through these generic services. Invalidate after
	// commit so a concurrent read cannot refill the cache with uncommitted data.
	evict := func(ctx context.Context) {
		evictTaxCache(ctx, repo)
	}
	withEviction := func(cfg crud.EntityConfig) crud.EntityConfig {
		cfg.AfterCreate = func(ctx context.Context, _ map[string]any) error { evict(ctx); return nil }
		cfg.AfterUpdate = func(ctx context.Context, _ string, _ map[string]any) error { evict(ctx); return nil }
		cfg.BeforeDelete = func(ctx context.Context, _ string) error { evict(ctx); return nil }
		// An archived rule must stop taxing at once, not when the cache expires.
		cfg.AfterLifecycle = func(ctx context.Context, _, _ string, _ map[string]any) error { evict(ctx); return nil }
		return cfg
	}
	zoneCfg := crud.EntityConfigWithNormalizers("TaxZone", "tax",
		func(_ context.Context, data map[string]any) error { return normalizeTaxZone(data, false) },
		func(_ context.Context, data map[string]any) error { return normalizeTaxZone(data, true) })
	ruleCfg := crud.EntityConfigWithNormalizers("TaxRule", "tax",
		taxRuleNormalizer(repo, false), taxRuleNormalizer(repo, true))
	var cs *crud.CompositeService
	zoneCfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		if err := validateDefaultZone(data); err != nil {
			return err
		}
		return releaseOtherDefaultZones(ctx, cs.Repo(), "", data)
	}
	zoneCfg.NormalizeUpdate = func(ctx context.Context, id string, patch map[string]any) error {
		if err := normalizeTaxZone(patch, true); err != nil {
			return err
		}
		return updateDefaultZone(ctx, cs.Repo(), id, patch)
	}
	zoneCfg = withEviction(zoneCfg)
	zoneCfg.AfterLifecycle = func(ctx context.Context, _, action string, row map[string]any) error {
		if action != crud.LifecycleRestore {
			if err := validateDefaultZone(row); err != nil {
				return err
			}
		}
		evict(ctx)
		return nil
	}
	zoneCfg.BeforeDelete = func(ctx context.Context, id string) error {
		if err := refuseDeletingZoneInUse(ctx, cs.Repo(), id); err != nil {
			return err
		}
		evict(ctx)
		return nil
	}
	cs = crud.NewCompositeServiceFromDeps(zoneCfg, deps)
	rulesSvc := crud.NewBaseServiceFromDeps[types.TaxRule](withEviction(ruleCfg), deps)

	return &DefaultService{
		CompositeService: cs,
		repo:             repo,
		rules:            rulesSvc,
		entries:          newTaxEntryService(deps),
	}
}

func validateDefaultZone(zone map[string]any) error {
	if isDefault, _ := zone["is_default"].(bool); !isDefault {
		return nil
	}
	archived, _ := zone["archived"].(bool)
	voided, _ := zone["voided"].(bool)
	if archived || voided || conv.AsString(zone["status"]) == "inactive" {
		return apperr.Validation("the default tax zone must be active; make another active zone the default first")
	}
	return nil
}

func updateDefaultZone(ctx context.Context, repo plugincaps.CRUDPort, id string, patch map[string]any) error {
	isDefault, changesDefault := patch["is_default"]
	_, changesStatus := patch["status"]
	_, changesArchive := patch["archived"]
	_, changesVoid := patch["voided"]
	if !changesDefault && !changesStatus && !changesArchive && !changesVoid {
		return nil
	}
	rows, _, err := repo.ListForUpdate(ctx, "TaxZone", map[string]any{"id": id}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return apperr.NotFound("TaxZone", id)
	}
	zone := rows[0]
	if changesDefault && isDefault != true && zone["is_default"] == true {
		return apperr.Validation("make another active zone the default before removing this default")
	}
	for key, value := range patch {
		zone[key] = value
	}
	if err := validateDefaultZone(zone); err != nil {
		return err
	}
	if changesDefault {
		return releaseOtherDefaultZones(ctx, repo, id, zone)
	}
	return nil
}

// releaseOtherDefaultZones clears is_default on the company's other default
// zones when data (a zone being saved as id, "" on create) is the default.
func releaseOtherDefaultZones(ctx context.Context, repo plugincaps.CRUDPort, id string, data map[string]any) error {
	if isDefault, _ := data["is_default"].(bool); !isDefault {
		return nil
	}
	scope := tenant.FromContext(ctx)
	tenantID := strings.TrimSpace(conv.AsString(data["tenant_id"]))
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" {
		companyID = scope.CompanyID
	}
	if tenantID == "" || companyID == "" {
		return nil
	}
	rows, _, err := repo.ListForUpdate(ctx, "TaxZone", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "is_default": true,
	}, 50, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		otherID := conv.AsString(row["id"])
		if otherID == "" || otherID == id {
			continue
		}
		released, err := repo.Update(ctx, "TaxZone", otherID, map[string]any{"is_default": false})
		if err != nil {
			return err
		}
		if err := crud.PublishUpdated(ctx, "TaxZone", otherID, row, released); err != nil {
			return err
		}
	}
	return nil
}

// refuseDeletingZoneInUse keeps the company's default zone and any zone that
// still has tax rates. Every taxed sale, invoice and bill is taxed by the
// default zone's rates: without it they all fail ("company has no default tax
// zone"), and a deleted zone's rates stayed behind, attached to nothing.
func refuseDeletingZoneInUse(ctx context.Context, repo plugincaps.CRUDPort, id string) error {
	zone, err := repo.Get(ctx, "TaxZone", id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	if zone == nil {
		return nil
	}
	if isDefault, _ := zone["is_default"].(bool); isDefault {
		return apperr.Validation("This is the company's default tax zone: sales and bills are taxed with its rates. Make another zone the default first.")
	}
	rules, _, err := repo.List(ctx, "TaxRule", map[string]any{"tax_zone_id": id, "__skip_total": true}, 1, 0)
	if err != nil {
		return err
	}
	if len(rules) > 0 {
		return apperr.Validation("This tax zone still has tax rates. Delete or move them first.")
	}
	return nil
}

func evictTaxCache(ctx context.Context, repo types.Repository) {
	tenantID := tenant.FromContext(ctx).TenantID
	if !db.AfterCommit(ctx, func() {
		repo.EvictTenantCache(context.WithoutCancel(ctx), tenantID)
	}) {
		repo.EvictTenantCache(ctx, tenantID)
	}
}

func (s *DefaultService) Rules() crud.Service {
	return s.rules
}

func (s *DefaultService) Entries() crud.Service {
	return s.entries
}

// PersistTaxEntriesForOrder creates one "applied" TaxEntry per tax_rule_id for a
// document, summing its lines' non-zero tax_amount (a return passes negative
// amounts). Lines missing either field are skipped. The rows are written through
// ctx, so they commit or roll back with the caller's transaction.
func (s *DefaultService) PersistTaxEntriesForOrder(
	ctx context.Context,
	entityType, entityID string,
	lines []map[string]any,
) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PersistTaxEntriesForOrder")
	defer span.End()

	if entityType == "" || entityID == "" {
		return nil
	}

	scope, err := taxEntryScope(ctx)
	if err != nil {
		return err
	}
	repo := s.CompositeService.Repo()

	// Idempotent per (entity, rule): a retry after a partial failure must not
	// record the same tax twice.
	recorded := map[string]map[string]any{}
	filters := taxEntryDocumentFilters(scope, entityType, entityID)
	for offset := int32(0); ; offset += taxEntryPageSize {
		page, _, err := repo.List(ctx, string(types.EntityTaxEntry), filters, taxEntryPageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range page {
			if !strings.EqualFold(conv.AsString(row["status"]), "voided") {
				ruleID := strings.TrimSpace(conv.AsString(row["tax_rule_id"]))
				if ruleID == "" {
					return apperr.Conflict("stored tax entry has no tax rule")
				}
				if _, exists := recorded[ruleID]; exists {
					return apperr.Conflict("document has more than one applied tax entry for rule " + ruleID)
				}
				recorded[ruleID] = row
			}
		}
		if len(page) < int(taxEntryPageSize) {
			break
		}
	}

	// One entry per rule for the document: lines sharing a rule are summed,
	// so the idempotency check above cannot drop a second line's tax.
	type ruleTotal struct {
		amount  float64
		rate    float64
		hasRate bool
	}
	totals := map[string]*ruleTotal{}
	order := []string{}
	for _, line := range lines {
		ruleID := strings.TrimSpace(conv.AsString(line["tax_rule_id"]))
		if ruleID == "" {
			continue
		}
		amount, ok := conv.AsFloat64(line["tax_amount"])
		if !ok {
			return apperr.Validation("tax_amount must be a finite number")
		}
		var rate float64
		hasRate := line["tax_rate"] != nil
		if hasRate {
			parsed, rateOK := conv.AsFloat64(line["tax_rate"])
			if !rateOK || parsed < 0 || parsed > 100 {
				return apperr.Validation("tax_rate must be between 0 and 100")
			}
			rate = money.Round(parsed, money.MaxDecimals)
		}
		t, seen := totals[ruleID]
		if !seen {
			t = &ruleTotal{}
			totals[ruleID] = t
			order = append(order, ruleID)
		}
		if hasRate {
			if t.hasRate && t.rate != rate {
				return apperr.Validation("tax_rate differs across lines for the same rule")
			}
			t.rate = rate
			t.hasRate = true
		}
		t.amount += amount
		if !finiteTaxNumber(t.amount) {
			return apperr.Validation("tax amount exceeds the supported range")
		}
	}
	// The line amounts are in the document currency's minor units already;
	// the sum sheds float noise at the finest any currency has.
	const maxTaxEntryMinor int64 = 99_999_999_999_999 // NUMERIC(14,4)
	entries := make([]map[string]any, 0, len(order))
	appliedAt := time.Now().UTC().Format(time.RFC3339)
	for _, ruleID := range order {
		t := totals[ruleID]
		minor, ok := money.ToMinorChecked(t.amount, money.MaxDecimals)
		if !ok || minor > maxTaxEntryMinor || minor < -maxTaxEntryMinor {
			return apperr.Validation("tax amount exceeds the supported range")
		}
		if existing := recorded[ruleID]; existing != nil {
			storedAmount, amountOK := conv.AsFloat64(existing["amount"])
			if !amountOK {
				return apperr.Conflict("stored tax entry for rule " + ruleID + " has invalid amount or rate")
			}
			storedRate := 0.0
			if existing["rate"] != nil {
				parsed, rateOK := conv.AsFloat64(existing["rate"])
				if !rateOK {
					return apperr.Conflict("stored tax entry for rule " + ruleID + " has invalid amount or rate")
				}
				storedRate = parsed
			} else if t.hasRate {
				return apperr.Conflict("stored tax entry for rule " + ruleID + " has invalid amount or rate")
			}
			storedMinor, storedOK := money.ToMinorChecked(storedAmount, money.MaxDecimals)
			if !storedOK || storedMinor != minor || money.Round(storedRate, money.MaxDecimals) != t.rate {
				return apperr.Conflict("applied tax entry for rule " + ruleID + " differs from this document")
			}
			delete(recorded, ruleID)
			continue
		}
		if minor == 0 {
			continue
		}
		entry := map[string]any{
			"id":          uuid.New().String(),
			"entity_type": entityType,
			"entity_id":   entityID,
			"tax_rule_id": ruleID,
			"amount":      money.FromMinor(minor, money.MaxDecimals),
			"rate":        t.rate,
			"status":      "applied",
			"applied_at":  appliedAt,
		}
		entry["tenant_id"] = scope.TenantID
		entry["company_id"] = scope.CompanyID
		entries = append(entries, entry)
	}
	for ruleID := range recorded {
		return apperr.Conflict("applied tax entry for rule " + ruleID + " is absent from this document")
	}
	for _, entry := range entries {
		if _, err := repo.Create(ctx, string(types.EntityTaxEntry), entry); err != nil {
			return err
		}
	}
	return nil
}

// VoidTaxEntriesForEntity voids a document's applied TaxEntry rows (applied ->
// voided) through ctx, so the void commits
// or rolls back with the caller's transaction. Already-voided rows are left alone.
func (s *DefaultService) VoidTaxEntriesForEntity(ctx context.Context, entityType, entityID, reason string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.VoidTaxEntriesForEntity")
	defer span.End()

	if entityType == "" || entityID == "" {
		return nil
	}
	scope, err := taxEntryScope(ctx)
	if err != nil {
		return err
	}
	repo := s.CompositeService.Repo()
	filters := taxEntryDocumentFilters(scope, entityType, entityID)
	filters["status"] = "applied"
	var rows []map[string]any
	for offset := int32(0); ; offset += taxEntryPageSize {
		page, _, err := repo.ListForUpdate(ctx, string(types.EntityTaxEntry), filters, taxEntryPageSize, offset)
		if err != nil {
			return err
		}
		rows = append(rows, page...)
		if len(page) < int(taxEntryPageSize) {
			break
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	reason = strings.TrimSpace(reason)
	for _, row := range rows {
		update := map[string]any{"status": "voided", "voided_at": now, "updated_at": now}
		if reason != "" {
			update["void_reason"] = reason
		}
		if _, err := repo.Update(ctx, string(types.EntityTaxEntry), conv.AsString(row["id"]), update); err != nil {
			return err
		}
	}
	return nil
}

func taxEntryDocumentFilters(scope tenant.Scope, entityType, entityID string) map[string]any {
	return map[string]any{
		"entity_type": entityType, "entity_id": entityID,
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"__skip_total": true,
	}
}

func taxEntryScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return tenant.Scope{}, apperr.Forbidden("tax entries require tenant and company scope")
	}
	return scope, nil
}

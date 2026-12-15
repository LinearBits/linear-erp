package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
)

// DefaultZoneFor is the default zone of a new company that charges rate
// percent of sales tax named taxName ("VAT"; "" names it "Sales tax"). A
// company with a locale pack (Egypt; nil for none) gets the pack's default
// zone, charging the pack's rules when rate is the pack's standard rate (its
// first rule's) and one rule at rate otherwise. A zero rate charges nothing.
func DefaultZoneFor(rate float64, taxName string, locale *localepack.Locale) types.DefaultZone {
	zone := types.DefaultZone{Name: "Standard"}
	var packRules []localepack.TaxRule
	if locale != nil {
		if pz, ok := locale.DefaultTaxZone(); ok {
			zone = types.DefaultZone{Name: pz.Name, Description: pz.Description, CountryCode: pz.CountryCode}
			packRules = pz.Rules
		}
	}
	if rate == 0 {
		return zone
	}
	if len(packRules) > 0 && packRules[0].Rate == rate {
		for _, r := range packRules {
			zone.Rules = append(zone.Rules, types.DefaultZoneRule{Name: r.Name, Code: r.Code, Rate: r.Rate})
		}
		return zone
	}
	name, code := "Sales tax", "SALES"
	if taxName = strings.TrimSpace(taxName); taxName != "" {
		name = taxName
		if taxName == "VAT" || taxName == "GST" {
			code = taxName
		}
	}
	zone.Rules = []types.DefaultZoneRule{{Name: name, Code: code, Rate: rate}}
	return zone
}

// SetUpDefaultZone gives a newly provisioned company its default tax zone and
// the zone's rules. A company that already has a default zone keeps it, and
// the zone gets the rules of spec whose code it lacks. Each step commits on
// its own, so a redelivery finishes what an earlier attempt began.
func (s *DefaultService) SetUpDefaultZone(ctx context.Context, tenantID, companyID string, spec types.DefaultZone) error {
	for _, r := range spec.Rules {
		if !finiteTaxNumber(r.Rate) || r.Rate <= 0 || r.Rate > 100 {
			return apperr.Validation("sales tax rate must be between zero and 100")
		}
	}
	zone, err := s.repo.GetDefaultZone(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	zoneID := ""
	if zone != nil {
		if zone.CompanyID != companyID {
			// A tenant-wide default zone already applies to the company.
			return nil
		}
		zoneID = zone.ID
	} else {
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = "Standard"
		}
		row := map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
			"name":       name,
			"is_default": true,
		}
		if spec.Description != "" {
			row["description"] = spec.Description
		}
		if spec.CountryCode != "" {
			row["country_code"] = spec.CountryCode
		}
		created, err := s.Create(ctx, row)
		if err != nil {
			return fmt.Errorf("create default tax zone: %w", err)
		}
		zoneID = fmt.Sprint(created["id"])
	}
	if len(spec.Rules) == 0 {
		return nil
	}
	rules, err := s.repo.GetRulesByZone(ctx, tenantID, companyID, zoneID)
	if err != nil {
		return err
	}
	has := make(map[string]bool, len(rules))
	for _, r := range rules {
		has[r.Code] = true
	}
	for _, r := range spec.Rules {
		if has[r.Code] {
			continue
		}
		if _, err := s.rules.Create(ctx, map[string]any{
			"tenant_id":   tenantID,
			"company_id":  companyID,
			"tax_zone_id": zoneID,
			"name":        r.Name,
			"code":        r.Code,
			"rate":        r.Rate,
			"is_active":   true,
		}); err != nil {
			return fmt.Errorf("create default tax rule %s: %w", r.Code, err)
		}
	}
	return nil
}

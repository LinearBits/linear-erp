package types

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

const EntityTaxEntry = "TaxEntry"

type TaxZone struct {
	store.BaseModel
	Name        string `json:"name" db:"name"`
	CountryCode string `json:"country_code" db:"country_code"`
	StateCode   string `json:"state_code,omitempty" db:"state_code"`
	City        string `json:"city,omitempty" db:"city"`
	PostalCode  string `json:"postal_code,omitempty" db:"postal_code"`
	IsDefault   bool   `json:"is_default" db:"is_default"`
}

type TaxRule struct {
	store.BaseModel
	TaxZoneID       string  `json:"tax_zone_id"          db:"tax_zone_id"`
	Name            string  `json:"name"                 db:"name"`
	Code            string  `json:"code"                 db:"code"`
	Rate            float64 `json:"rate"                 db:"rate"`
	Type            string  `json:"type"                 db:"type"`
	Priority        int     `json:"priority"             db:"priority"`
	IsCompound      bool    `json:"is_compound"          db:"is_compound"`
	IsActive        bool    `json:"is_active"            db:"is_active"`
	ProductCategory string  `json:"product_category,omitempty" db:"product_category"`
}

// PastRules are the rules a company charged from From to Until.
type PastRules struct {
	From, Until time.Time
	Rules       []*TaxRule
}

// Repository reads the zone/rule engine's configuration (cached). Zones and
// rules are written through the generic entity services, which evict the cache.
type Repository interface {
	GetDefaultZone(ctx context.Context, tenantID, companyID string) (*TaxZone, error)
	GetRulesByZone(ctx context.Context, tenantID, companyID, zoneID string) ([]*TaxRule, error)
	// GetPastRules is every set of rules in force between since and until that
	// has been replaced, the latest first.
	GetPastRules(ctx context.Context, tenantID, companyID string, since, until time.Time) ([]PastRules, error)
	GetZoneByID(ctx context.Context, tenantID, companyID, id string) (*TaxZone, error)
	// EvictTenantCache drops the tenant's cached zones and rules on every replica.
	EvictTenantCache(ctx context.Context, tenantID string)
}

type Service interface {
	crud.Service
	Rules() crud.Service
	Entries() crud.Service
	// LineTaxes, PastLineTaxes and TaxRates are the tax engine (plugincaps.TaxCalculationPort).
	LineTaxes(ctx context.Context, tenantID, companyID string, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error)
	PastLineTaxes(ctx context.Context, tenantID, companyID string, lines []plugincaps.LineTaxInput, since, until time.Time) ([]plugincaps.PastLineTaxes, error)
	TaxRates(ctx context.Context, tenantID, companyID string) (plugincaps.TaxRateTable, error)
	// PersistTaxEntriesForOrder and VoidTaxEntriesForEntity write through ctx,
	// so they commit or roll back with the caller's transaction.
	PersistTaxEntriesForOrder(ctx context.Context, entityType, entityID string, lines []map[string]any) error
	VoidTaxEntriesForEntity(ctx context.Context, entityType, entityID, reason string) error
	// SetUpDefaultZone gives a new company its default zone and the zone's
	// rules.
	SetUpDefaultZone(ctx context.Context, tenantID, companyID string, zone DefaultZone) error
}

// DefaultZone is the default tax zone a new company starts with: its name
// ("Standard" when empty), description and country, and the rules it
// charges (none for a company that charges no sales tax).
type DefaultZone struct {
	Name, Description, CountryCode string
	Rules                          []DefaultZoneRule
}

// DefaultZoneRule is a rule of a new company's default zone; Rate is a percent.
type DefaultZoneRule struct {
	Name, Code string
	Rate       float64
}

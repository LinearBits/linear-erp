package plugincaps

import "context"

// A new company gets operational and accounting defaults from the suites
// that own them in the transaction that creates it. The system module calls each
// hook only when its provider is available; a build or a tenant without the
// suite simply gets no default of that kind.
const (
	CapInventoryProvisioning = "inventory.provisioning"
	CapPOSProvisioning       = "pos.provisioning"
	CapFinanceProvisioning   = "finance.provisioning"
	CapTaxProvisioning       = "tax.provisioning"
)

// CompanyDefaults names the company being provisioned and who provisions it
// ("" for nobody in particular).
type CompanyDefaults struct {
	TenantID  string
	CompanyID string
	CreatedBy string
}

// WarehouseProvisioningPort is provided by inventory.
type WarehouseProvisioningPort interface {
	// CreateDefaultWarehouse inserts the company's main warehouse and returns
	// its id.
	CreateDefaultWarehouse(ctx context.Context, company CompanyDefaults) (warehouseID string, err error)
}

// RegisterProvisioningPort is provided by pos.
type RegisterProvisioningPort interface {
	// CreateDefaultRegister inserts the company's first register, closed, in
	// warehouseID ("" for no warehouse).
	CreateDefaultRegister(ctx context.Context, company CompanyDefaults, warehouseID string) error
	// TillsByCompany counts the tills in use in each of the workspace's
	// companies, leaving out exceptID ("" for none).
	TillsByCompany(ctx context.Context, tenantID, exceptID string) (map[string]int, error)
}

type FinanceProvisioningPort interface {
	CreateDefaultChart(ctx context.Context, company CompanyDefaults) error
}

type SalesTaxDefaults struct {
	Rate   float64
	Name   string
	Chosen bool
}

type TaxProvisioningPort interface {
	CreateDefaultTaxZone(ctx context.Context, company CompanyDefaults, salesTax SalesTaxDefaults) error
}

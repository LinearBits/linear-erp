package plugincaps

import "context"

// ---------------------------------------------------------------------------
// pos.registers
// ---------------------------------------------------------------------------

// CapPOSRegisters is the POS module's register reads for other suites.
const CapPOSRegisters = "pos.registers"

// POSRegistersPort is provided by the POS module (owner of registers).
// Methods run on the transaction carried by ctx, when there is one.
type POSRegistersPort interface {
	// RegisterWarehouse returns the warehouse of the company's register (""
	// when it has none); found is false when the register does not exist or
	// is deleted.
	RegisterWarehouse(ctx context.Context, tenantID, companyID, registerID string) (warehouseID string, found bool, err error)
	// RegistersIn returns the ids of the company's registers that stand in
	// warehouseIDs.
	RegistersIn(ctx context.Context, tenantID, companyID string, warehouseIDs []string) ([]string, error)
}

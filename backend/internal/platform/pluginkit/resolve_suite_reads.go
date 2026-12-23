package pluginkit

import "github.com/LinearBits/linear-erp/internal/platform/plugincaps"

// Typed refs for the read ports that replaced cross-suite raw SQL: each
// owning module computes the figures over its own tables.
var (
	SalesReportingCapability        = CapabilityRef[plugincaps.SalesReportingPort](plugincaps.CapSalesReporting)
	FinanceDocumentsCapability      = CapabilityRef[plugincaps.FinanceDocumentsPort](plugincaps.CapFinanceDocuments)
	InventoryLowStockCapability     = CapabilityRef[plugincaps.InventoryLowStockPort](plugincaps.CapInventoryLowStock)
	InventoryReorderCapability      = CapabilityRef[plugincaps.InventoryReorderPort](plugincaps.CapInventoryReorder)
	CatalogProductReadsCapability   = CapabilityRef[plugincaps.CatalogProductReadsPort](plugincaps.CapCatalogProductReads)
	PurchasingCommitmentsCapability = CapabilityRef[plugincaps.PurchasingCommitmentsPort](plugincaps.CapPurchasingCommitments)
	ForecastProductMoveCapability   = CapabilityRef[plugincaps.ForecastProductMovePort](plugincaps.CapForecastProductMove)
	POSRegistersCapability          = CapabilityRef[plugincaps.POSRegistersPort](plugincaps.CapPOSRegisters)
)

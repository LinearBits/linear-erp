package catalog

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var catalogManifest = pluginkit.New("catalog").
	Title("Product Catalog").
	Description("Products, variants, categories, brands, attributes, units of measure and barcode management.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapInventoryLookup),
		pluginkit.Capability(plugincaps.CapInventoryStock),
		pluginkit.Capability(plugincaps.CapPurchasingLookup),
		pluginkit.Capability(plugincaps.CapSalesLookup),
		// A product moved to another company takes its forecasts along.
		pluginkit.Capability(plugincaps.CapForecastProductMove),
		// A product on an invoice is not deleted or moved to another company.
		pluginkit.Capability(plugincaps.CapFinanceDocuments),
	).
	Provides(
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapCatalogProductSnapshot),
		pluginkit.Capability(plugincaps.CapCatalogProductReads),
		// Tracking flags, styles, product census and labels for inventory.
		pluginkit.Capability(plugincaps.CapCatalogStockFacts),
	).
	PermSet("product").
	PermSet("productvariant").
	PermSet("category").
	PermSet("brand").
	// A product is retired by archiving (the list's Archive and Restore
	// actions); the Services, Goods and Point of Sale presets filter by
	// product_type and available_in_pos.
	EntityWithListPolicy("product", "products", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable|pluginkit.FlagArchivable, []string{
		"is_active", "supplier_id", "track_inventory", "category_id", "sku", "barcode",
		"scale_number", "product_type", "available_in_pos",
		// Settings → Tax counts the exempt products.
		"tax_category",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"name"}).
	// A variant is active through is_active. It has no status. On-hand stock
	// is recorded by inventory, not by a variant save.
	EntityWithListPolicy("productvariant", "product_variants", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable, []string{
		"product_id", "barcode", "is_active", "scale_number", "sku", "tax_category",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"product_id", "name", "sku"}).
	// A category is active through is_active. It has no status. The list
	// filters on that flag and on the parent.
	EntityWithListPolicy("category", "categories", pluginkit.FlagStandardIsolation, []string{
		"is_active", "parent_id",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"name"}).
	// A brand is active through is_active. It has no status. The brands page
	// archives a brand and filters the list on that flag.
	EntityWithListPolicy("brand", "brands", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{
		"is_active",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"name"}).
	// A unit is active through is_active. It has no status. The list filters
	// by type and by that flag, and the page archives a unit.
	EntityWithListPolicy("unitofmeasure", "unit_of_measures", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal|pluginkit.FlagArchivable, []string{
		"is_active", "uom_type", "is_base_unit",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"name", "abbreviation"}).
	// An attribute is active through is_active. It has no status. The form
	// writes the name, the code, and that flag. The values editor lists
	// attributes by name.
	EntityWithListPolicy("productattribute", "product_attributes", pluginkit.FlagStandardIsolation, []string{"is_active"}, []string{"attribute_name"}).
	WithEntityLifecycle(nil, "", []string{"attribute_name", "attribute_code"}).
	// A price change is written when a product price is saved. The row is
	// read-only; a generic or workflow write cannot create or edit one.
	EntityWithListPolicy("pricehistory", "price_histories", pluginkit.FlagStandardIsolation, []string{"product_id"}, nil).
	WithEntityReadOnly().
	// A package is a catalog row. A save sets the name, the units, and is_active.
	EntityWithListPolicy("package", "packages", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{"is_active"}, nil).
	Functions(
		"bulkUpdateProducts",
		"productEditHistory",
		"duplicateVariant",
		"importVariantsFromCsv",
		"importProducts",
		"validateBarcodesUnique",
		"getProductNavigation",
		"getProductQuickStats",
		"lookupBarcode",
		"getProductComponents",
		"setProductComponents",
		"getItemUnits",
	).
	Build()

func (m *CatalogModule) Manifest() pluginkit.Manifest { return catalogManifest }

var _ pluginkit.Plugin = (*CatalogModule)(nil)

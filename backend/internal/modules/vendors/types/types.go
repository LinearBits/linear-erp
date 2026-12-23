package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityVendor         = "Vendor"
	EntityVendorContract = "VendorContract"
	// EntityVendorItem is a price on a supplier's list.
	EntityVendorItem = "VendorItem"
)

// Vendors and their contracts have no voided status: they are archived, never voided.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the vendors entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "vendors",
		Title:            "Vendor Management",
		Description:      "Vendor records, their price lists and the contracts agreed with them",
		CatalogStatus:    "production",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityVendor,
				Table:           "vendors",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"active", "inactive", "draft", "pending", "suspended"},
				DefaultStatus:   "active",
				RequiredFields:  []string{"name"},
				Transitions: []pluginkit.StatusTransition{
					{From: "inactive", To: "active"},
					{From: "pending", To: "active"},
					{From: "draft", To: "active"},
					{From: "suspended", To: "active"},
					{From: "active", To: "suspended"},
				},
			},
			{
				Name:                EntityVendorContract,
				Table:               "vendor_contracts",
				PolicyFlags:         archiveOnly,
				AllowedFilterFields: []string{"vendor_id", "end_date"},
				AllowedSortFields:   []string{"end_date"},
				AllowedStatuses:     []string{"draft", "active", "expired", "terminated"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"name"},
			},
			{
				// A price is ended by its date or deleted: an order keeps the
				// price it was raised at.
				Name:                EntityVendorItem,
				Table:               "vendor_items",
				PolicyFlags:         pluginkit.FlagStandardIsolation,
				AllowedFilterFields: []string{"vendor_id", "product_id", "currency", "valid_to"},
				AllowedSortFields:   []string{"unit_price", "min_quantity", "valid_from"},
				RequiredFields:      []string{"vendor_id", "product_id", "unit_price"},
			},
		},
		Provides: []pluginkit.Capability{plugincaps.CapVendorLookup},
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization},
		// The bank details on a supplier: see entitypolicy.VendorBankFields.
		Permissions: []entityplugin.PermissionSpec{{Resource: "vendorbank", Actions: []string{"view", "edit"}}},
		Functions: []string{
			"activateVendor",
			"suspendVendor",
			"getSupplierPrices",
		},
	}
}

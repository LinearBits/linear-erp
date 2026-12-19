package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// The FixedAsset entity is registered by finance; this plugin owns asset
// categories and the asset's life on the books: acquisition, depreciation
// and disposal, each with its journal.
const (
	EntityAssetCategory        = "AssetCategory"
	EntityDepreciationSchedule = "DepreciationSchedule"
	EntityDepreciationEntry    = "DepreciationEntry"
)

func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "assets",
		Title:            "Fixed Assets",
		Description:      "Fixed asset register with depreciation schedules posted to the ledger",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityAssetCategory,
				Table:           "asset_categories",
				PolicyFlags:     pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable,
				AllowedStatuses: []string{"active", "inactive", "archived"},
				DefaultStatus:   "active",
				RequiredFields:  []string{"name"},
			},
			{
				Name:            EntityDepreciationSchedule,
				Table:           "depreciation_schedules",
				AllowedStatuses: []string{"draft", "active", "posted"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name", "asset_id", "useful_life_months"},
				// An asset's schedule.
				AllowedFilterFields: []string{"asset_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "active"},
					{From: "active", To: "posted"},
				},
			},
			{
				// Entries are written only with their journal, by posting.
				Name:            EntityDepreciationEntry,
				Table:           "depreciation_entries",
				ReadOnly:        true,
				AllowedStatuses: []string{"posted"},
				DefaultStatus:   "posted",
				// An asset's (or a schedule's) depreciation history, by month.
				AllowedFilterFields: []string{"asset_id", "schedule_id", "entry_date"},
				AllowedSortFields:   []string{"entry_date"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "fixedasset", Actions: []string{"edit"}},
			{Resource: "depreciationschedule", Actions: []string{"edit"}},
		},
		Requires: []pluginkit.Capability{
			pluginkit.Capability(plugincaps.CapFinancePost),
		},
		Functions: []string{
			"acquireAsset",
			"disposeAsset",
			"activateDepreciationSchedule",
			"postDepreciationEntry",
			"runDepreciation",
		},
	}
}

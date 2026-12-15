package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// PluginSpec returns the returns entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "returns",
		Title:            "Returns & Exchanges",
		Description:      "Customer returns, exchanges and refunds against the original sale",
		CatalogStatus:    "production",
		EnabledByDefault: true,
		Provides:         []pluginkit.Capability{plugincaps.CapReturnsProcess},
		Requires:         []pluginkit.Capability{plugincaps.CapAuthorization, plugincaps.CapSalesPolicy, plugincaps.CapSalesLookup},
		Permissions:      []entityplugin.PermissionSpec{{Resource: "return", Actions: []string{"view"}}},
		Functions: []string{
			"validateReturn",
			"getReturnMetrics",
		},
	}
}

package authztest

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCoreLookups registers CRUD-backed catalog/HR/customer lookups and a
// real authorization port. Use this for unit tests that exercise
// cross-module list/init paths without booting provider plugins.
//
// Lives in authztest (not testutil) so authcore tests can import testutil mocks
// without an import cycle through authztest → authcore.
func RegisterCoreLookups(reg pluginkit.ServiceRegistry, crud plugincaps.CRUDPort) {
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crud))
	reg.Register(plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crud))
	reg.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(crud))
	reg.Register(plugincaps.CapAuthorization, RealAuthorizationPort())
}

package edge_functions

import (
	edgefunctionstypes "github.com/LinearBits/linear-erp/internal/modules/edge_functions/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds edge_functions entity CRUD services onto the
// composition-root EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc edgefunctionstypes.Service) {
	binder.Register("ServerlessFunction", svc)
}

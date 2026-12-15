package crud

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Binder returns a pluginkit.EntityCRUDBinder over this registry so the
// composition root can inject entity CRUD registration without modules
// calling the process-wide crud.Register facade.
func (r *ServiceRegistry) Binder() pluginkit.EntityCRUDBinder {
	return entityCRUDBinder{reg: r}
}

type entityCRUDBinder struct {
	reg *ServiceRegistry
}

func (b entityCRUDBinder) Register(entityName string, service any) {
	svc, ok := service.(Service)
	if !ok || svc == nil {
		return
	}
	b.reg.Register(entityName, svc)
}

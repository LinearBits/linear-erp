package edge_functions

import (
	"context"
	"encoding/json"

	edgefunctionssvc "github.com/LinearBits/linear-erp/internal/modules/edge_functions/service"
	edgefunctionstypes "github.com/LinearBits/linear-erp/internal/modules/edge_functions/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type EdgeFunctionsModule struct {
	pluginkit.NoOpMethods
	svc  edgefunctionstypes.Service
	deps pluginkit.ServiceDeps
}

func NewModule(deps pluginkit.ServiceDeps) *EdgeFunctionsModule {
	mod := &EdgeFunctionsModule{
		svc:  edgefunctionssvc.NewService(deps),
		deps: deps,
	}
	RegisterCRUDServices(deps.EntityCRUD, mod.svc)
	return mod
}

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *EdgeFunctionsModule) Name() string { return "edge_functions" }

func (m *EdgeFunctionsModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "edge_functions")
	reg.RegisterFunc("edgeFunctionsInvoke", func(ctx context.Context, payload json.RawMessage) (any, error) {
		var req edgefunctionstypes.InvokeFunctionRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, apperr.Validation("invalid payload: " + err.Error())
		}
		return m.svc.InvokeFunction(ctx, req)
	}, functions.WithPermission("serverlessfunction", plugincaps.ActionManage), functions.WithoutRecord())
}

func (m *EdgeFunctionsModule) RegisterRoutes(r any) {}

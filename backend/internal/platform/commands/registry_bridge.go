package commands

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// WireDeps supplies services for command bus handlers.
type WireDeps struct {
	Registry pluginkit.ServiceRegistry
}

type commandRegistration struct {
	name       string
	fromJSON   func(json.RawMessage) (Command, error)
	permission functions.RegistryOption
	record     functions.RecordKey
}

// WireBus registers typed command handlers on the bus.
func WireBus(bus *Bus, deps WireDeps) {
	Register(bus, ProcessSaleTransactionHandler(deps))
	Register(bus, ProcessVoidTransactionHandler(deps))
	Register(bus, SettleCustomerDueHandler(deps))
	Register(bus, ExecuteWorkflowHandler{Workflow: registryWorkflowPort{reg: deps.Registry}})
}

// AttachToRegistry exposes command-bus handlers as named function registry entries.
func AttachToRegistry(registry *functions.Registry, bus *Bus) {
	AttachFilteredToRegistry(registry, bus, nil)
}

// AttachFilteredToRegistry attaches command-bus handlers for which allow(name)
// returns true (or all handlers when allow is nil), allowing selective suite
// builds to omit cross-suite command RPCs whose owning module is absent.
func AttachFilteredToRegistry(registry *functions.Registry, bus *Bus, allow func(name string) bool) {
	for _, reg := range commandRegistrations() {
		name := reg.name
		if allow != nil && !allow(name) {
			continue
		}
		fromJSON := reg.fromJSON
		registry.RegisterFunc(name, func(ctx context.Context, payload json.RawMessage) (any, error) {
			cmd, err := fromJSON(payload)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelError, "commands.registry.from_json_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "commands.AttachToRegistry"),
					slog.String(logging.FieldFailureStep, "from_json"),
					slog.String("command", name),
				)
				return nil, err
			}
			return bus.Dispatch(ctx, cmd)
		}, reg.permission, functions.WithRecord(reg.record.Entity, reg.record.IDKey))
	}
}

func commandRegistrations() []commandRegistration {
	return []commandRegistration{
		{
			name:       "processSaleTransaction",
			fromJSON:   func(p json.RawMessage) (Command, error) { return ProcessSaleTransactionFromJSON(p) },
			permission: functions.WithPermission("sale", platformauth.ActionCreate),
		},
		{
			name:     "processVoidTransaction",
			fromJSON: func(p json.RawMessage) (Command, error) { return ProcessVoidTransactionFromJSON(p) },
			// Any POS user may ask; VoidSale itself requires sale:void or a
			// supervisor's approval token.
			permission: functions.WithPermission("pos", platformauth.ActionAccess),
			record:     functions.RecordKey{Entity: "Sale", IDKey: "sale_id"},
		},
		{
			name:       "settleCustomerDue",
			fromJSON:   func(p json.RawMessage) (Command, error) { return SettleCustomerDueFromJSON(p) },
			permission: functions.WithPermission("payment", platformauth.ActionCreate),
			record:     functions.RecordKey{Entity: "Customer", IDKey: "customer_id"},
		},
		{
			name:     "executeWorkflow",
			fromJSON: func(p json.RawMessage) (Command, error) { return ExecuteWorkflowFromJSON(p) },
			// Running a workflow needs workflow:manage, the permission the REST
			// execute route checks; building one (create) does not include it.
			permission: functions.WithPermission("workflow", platformauth.ActionManage),
		},
	}
}

func resolveSalesCheckout(ctx context.Context, reg pluginkit.ServiceRegistry) (plugincaps.SalesCheckoutPort, error) {
	if reg == nil {
		err := apperr.Internal("sales checkout capability unavailable", nil)
		logging.LogInfraFailure(ctx, "commands.sales.checkout_unavailable", "commands.resolveSalesCheckout", "nil_registry", err)
		return nil, err
	}
	port, err := pluginkit.ResolveCapability(ctx, reg, pluginkit.SalesCheckoutCapability)
	if err != nil {
		err = apperr.Internal("sales checkout capability unavailable", err)
		logging.LogInfraFailure(ctx, "commands.sales.checkout_resolve_failed", "commands.resolveSalesCheckout", "resolve_capability", err)
		return nil, err
	}
	return port, nil
}

type registryWorkflowPort struct {
	reg pluginkit.ServiceRegistry
}

func (p registryWorkflowPort) ExecuteByTrigger(
	ctx context.Context,
	req plugincaps.WorkflowExecutionRequest,
) (plugincaps.WorkflowExecutionResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.WorkflowExecutionResult{}, err
	}
	return port.ExecuteByTrigger(ctx, req)
}

func (p registryWorkflowPort) GetExecutionStatus(ctx context.Context, executionID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetExecutionStatus(ctx, executionID)
}

func (p registryWorkflowPort) resolve(ctx context.Context) (plugincaps.WorkflowExecutePort, error) {
	if p.reg == nil {
		return nil, apperr.NotImplemented("workflow capability unavailable")
	}
	port, err := pluginkit.ResolveCapability(ctx, p.reg, pluginkit.WorkflowCapability)
	if err != nil {
		if errors.Is(err, pluginkit.ErrNotFound) {
			return nil, apperr.NotImplemented("workflow capability unavailable")
		}
		err = apperr.Internal("workflow capability has unexpected type", err)
		logging.LogInfraFailure(ctx, "commands.workflow.resolve_failed", "commands.registryWorkflowPort.resolve", "resolve_capability", err)
		return nil, err
	}
	if port == nil {
		return nil, apperr.NotImplemented("workflow capability unavailable")
	}
	return port, nil
}

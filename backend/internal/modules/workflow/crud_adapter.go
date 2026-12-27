package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// erpAdapter is how workflow ERP nodes reach the ERP: entity records through
// the shared entity policy (entityaccess, the same implementation the entity
// API uses) and ERP functions through the function registry under each
// function's own permission.
//
// Every call is made as one principal. A run a signed-in user started (manual
// run, test run, run-node) or one pinned to a role keeps that identity. A run
// nobody signed in started (schedule, ERP event, signed webhook call, resumed
// process run) acts as the workflow owner, with the owner's own role, data
// scope and field permissions. A run with neither is refused.
type erpAdapter struct {
	authz         plugincaps.AuthorizationPort
	access        *entityaccess.Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	functions     func() *functions.Registry
	owners        func() pluginOwners
}

// ERPDeps are the host services the ERP adapter needs besides the CRUD port,
// transaction manager and outbox every workflow service already has.
type ERPDeps struct {
	// Services resolves an entity's CRUD service. The module builds it over the
	// host's event bus and cache; nil gets a resolver without them.
	Services *entityaccess.Resolver
	// PluginEnabled reports whether a plugin is enabled for a tenant; nil
	// leaves entities and functions ungated.
	PluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	// Functions returns the host's function registry; nil leaves the action
	// and report nodes without ERP functions.
	Functions func() *functions.Registry
	// Rules puts the company's own rules to every write and action of the ERP;
	// the service gives it the rules that are live.
	Rules *rulehooks.Judge
}

// newERPAdapter wires the adapter. It returns nil when the service has no
// CRUD port, transaction manager or outbox, so ERP nodes then fail with a
// clear "not configured" error instead of reaching a half-wired ERP.
func newERPAdapter(deps ServiceDeps) *erpAdapter {
	if deps.CRUD == nil || deps.TxMgr == nil || deps.Outbox == nil {
		return nil
	}
	services := deps.ERP.Services
	if services == nil {
		services = entityaccess.NewResolver(crud.DefaultRegistry(), deps.CRUD, nil, nil, deps.Outbox, deps.TxMgr)
	}
	registry := deps.ERP.Functions
	if registry == nil {
		registry = func() *functions.Registry { return nil }
	}
	authz := authorizationPort()
	return &erpAdapter{
		authz:         authz,
		access:        entityaccess.New(deps.CRUD, deps.TxMgr, authz, services),
		pluginEnabled: deps.ERP.PluginEnabled,
		functions:     registry,
		owners:        sync.OnceValue(manifestOwners),
	}
}

// pluginOwners maps each manifest-declared entity (normalized name) and
// function to the plugin that owns it.
type pluginOwners struct {
	entities  map[string]string
	functions map[string]string
}

func manifestOwners() pluginOwners {
	owners := pluginOwners{entities: map[string]string{}, functions: map[string]string{}}
	for _, manifest := range pluginkit.All() {
		for _, entity := range manifest.Entities {
			owners.entities[entitypolicy.NormalizeEntity(entity.Name)] = manifest.ID
		}
		for _, fn := range manifest.Functions {
			owners.functions[fn] = manifest.ID
		}
	}
	return owners
}

// principal returns the context of the user the run acts for and a name for
// that user in error messages.
func (a *erpAdapter) principal(ctx context.Context) (context.Context, string, error) {
	scope := tenant.FromContext(ctx)
	if scope.Role != "" {
		return ctx, "workflow run", nil
	}
	owner := nodes.ActingUser(ctx)
	if owner == "" {
		return nil, "", apperr.Forbidden("workflow run has no user to act for; ERP access is refused")
	}
	ownerCtx, err := plugincaps.ContextForUser(ctx, a.authz, plugincaps.AuthorizeRequest{
		UserID: owner, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil {
		return nil, "", apperr.Forbidden(ownerGoneMessage(nodes.WorkflowName(ctx), apperr.ClientMessage(err)))
	}
	return ownerCtx, "workflow owner", nil
}

// ownerGoneMessage tells the person reading a failed run what stopped it and
// what to do when the workflow's owner can no longer act in the run's company
// (their role was removed, their account closed or moved).
func ownerGoneMessage(workflowName, cause string) string {
	subject := "this workflow"
	if workflowName != "" {
		subject = fmt.Sprintf("workflow %q", workflowName)
	}
	return fmt.Sprintf("The owner of %s can no longer act in this company (%s), so the run was stopped. Restore the owner's role, or duplicate the workflow so the copy runs with your permissions and turn this one off.", subject, cause)
}

// requirePlugin refuses an entity or function whose owning plugin is disabled
// for the tenant. Core entities no plugin declares are not gated.
func (a *erpAdapter) requirePlugin(ctx context.Context, pluginID string) error {
	if a.pluginEnabled == nil || pluginID == "" {
		return nil
	}
	enabled, err := a.pluginEnabled(ctx, tenant.FromContext(ctx).TenantID, pluginID)
	if err != nil {
		return fmt.Errorf("check plugin %q: %w", pluginID, err)
	}
	if !enabled {
		return apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled,
			fmt.Sprintf("plugin %q is not enabled for this tenant", pluginID))
	}
	return nil
}

// nameSubject prefixes a refusal with whom the run acted as ("workflow run",
// "workflow owner"), keeping its code: the run's log and the person reading
// the failed step need to know whose permission was missing. apperr.Wrap
// keeps a client error's message as it is, so it cannot say that.
func nameSubject(subject string, err error) error {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		named := *appErr
		named.Message = subject + ": " + appErr.Message
		return &named
	}
	return apperr.Wrap(subject, err)
}

func (a *erpAdapter) entityOwner(entity string) string {
	if owner, ok := a.owners().entities[entitypolicy.NormalizeEntity(entity)]; ok {
		return owner
	}
	owner, _ := crud.DefaultRegistry().ModuleOwner(entity)
	return owner
}

// enter runs every gate the entity API puts in front of a handler and returns
// the principal's context for the call.
func (a *erpAdapter) enter(ctx context.Context, entityType, action string) (context.Context, error) {
	pctx, subject, err := a.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.requirePlugin(pctx, a.entityOwner(entityType)); err != nil {
		return nil, err
	}
	if err := entityaccess.Authorize(pctx, a.authz, entityType, action); err != nil {
		return nil, nameSubject(subject, err)
	}
	return pctx, nil
}

func (a *erpAdapter) Create(ctx context.Context, entityType string, data map[string]any) (map[string]any, error) {
	pctx, err := a.enter(ctx, entityType, plugincaps.ActionCreate)
	if err != nil {
		return nil, err
	}
	return a.access.Create(pctx, entityType, data)
}

func (a *erpAdapter) Update(ctx context.Context, entityType, entityID string, data map[string]any) (map[string]any, error) {
	pctx, err := a.enter(ctx, entityType, plugincaps.ActionEdit)
	if err != nil {
		return nil, err
	}
	return a.access.Update(pctx, entityType, entityID, data)
}

func (a *erpAdapter) Get(ctx context.Context, entityType, entityID string) (map[string]any, error) {
	pctx, err := a.enter(ctx, entityType, plugincaps.ActionView)
	if err != nil {
		return nil, err
	}
	return a.access.Get(pctx, entityType, entityID)
}

func (a *erpAdapter) List(ctx context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
	pctx, err := a.enter(ctx, entityType, plugincaps.ActionView)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := a.access.List(pctx, entityType, filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, int(total), nil
}

func (a *erpAdapter) Delete(ctx context.Context, entityType, entityID string) error {
	pctx, err := a.enter(ctx, entityType, plugincaps.ActionDelete)
	if err != nil {
		return err
	}
	return a.access.Delete(pctx, entityType, entityID)
}

// Call implements nodes.ERPFunctions: the function runs as the principal when
// its plugin is enabled and the principal holds the function's registered
// permission, exactly as the functions API would run it.
func (a *erpAdapter) Call(ctx context.Context, function string, payload map[string]any) (any, error) {
	registry := a.functions()
	if registry == nil || !registry.Has(function) {
		return nil, apperr.NotFoundMsg(fmt.Sprintf("ERP function %q is not available", function))
	}
	pctx, subject, err := a.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.requirePlugin(pctx, a.owners().functions[function]); err != nil {
		return nil, err
	}
	if err := a.authorizeFunction(pctx, registry, function); err != nil {
		return nil, nameSubject(subject, err)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, apperr.BadRequest(fmt.Sprintf("payload of %s is not valid JSON: %v", function, err))
	}
	result, err := registry.Dispatch(pctx, function, raw)
	if err != nil {
		return nil, err
	}
	normalized := nodes.NormalizeValue(result)
	if functionFailed(result, normalized) {
		return nil, apperr.BadRequest(function + " did not succeed" + failureDetail(normalized))
	}
	return normalized, nil
}

// functionFailed reports a function that returned normally but declares its
// own failure, which the functions API answers with 400.
func functionFailed(result, normalized any) bool {
	if indicator, ok := result.(functions.SuccessIndicator); ok {
		return !indicator.IsSuccess()
	}
	object, _ := normalized.(map[string]any)
	success, declared := object["success"].(bool)
	return declared && !success
}

func failureDetail(normalized any) string {
	object, _ := normalized.(map[string]any)
	for _, key := range []string{"error", "message"} {
		if text, _ := object[key].(string); strings.TrimSpace(text) != "" {
			return ": " + strings.TrimSpace(text)
		}
	}
	return ""
}

// authorizeFunction checks the function's registered permission policy for the
// caller in ctx. A function without an explicit policy is refused.
func (a *erpAdapter) authorizeFunction(ctx context.Context, registry *functions.Registry, function string) error {
	policy, ok := registry.GetPermission(function)
	if !ok || (!policy.AllowAll && strings.TrimSpace(policy.Resource) == "") {
		return apperr.Forbidden("not allowed to run " + function + ": it declares no permission policy")
	}
	if policy.AllowAll {
		return nil
	}
	// Function RPCs list through repositories without the row scoping portal
	// customers rely on, so the functions API refuses them; so does a run.
	if tenant.FromContext(ctx).IsCustomer() {
		return apperr.Forbidden("not allowed to run " + function)
	}
	if err := a.authz.CheckPermission(ctx, policy.Resource, policy.Action); err != nil {
		return apperr.Forbidden(fmt.Sprintf("not allowed to run %s (needs %s:%s)", function, policy.Resource, policy.Action))
	}
	return nil
}

// ResolveLifecycle implements nodes.LifecycleResolver over the host's live
// functions.Registry so newly registered module lifecycle actions execute in
// erp-record-action without regenerating erp_catalog.gen.go.
func (a *erpAdapter) ResolveLifecycle(entityType, action string) (nodes.DynamicLifecycleSpec, bool) {
	registry := a.functions()
	if registry == nil {
		return nodes.DynamicLifecycleSpec{}, false
	}
	targetEntity := entitypolicy.NormalizeEntity(entityType)
	targetVerb := strings.ToLower(strings.TrimSpace(action))
	if targetEntity == "" || targetVerb == "" {
		return nodes.DynamicLifecycleSpec{}, false
	}
	for _, lc := range registry.ListLifecycles() {
		if entitypolicy.NormalizeEntity(lc.Entity) != targetEntity {
			continue
		}
		if len(lc.Actions) > 0 {
			for _, v := range lc.Actions {
				if strings.ToLower(strings.TrimSpace(v)) == targetVerb {
					return nodes.DynamicLifecycleSpec{
						Function:       lc.Name,
						EntityType:     lc.Entity,
						Verb:           targetVerb,
						IDKey:          lc.IDKey,
						ReasonKey:      lc.ReasonKey,
						ReasonRequired: lc.ReasonRequired,
						ActionKey:      lc.ActionKey,
					}, true
				}
			}
			continue
		}
		if strings.ToLower(strings.TrimSpace(lc.Verb)) == targetVerb {
			return nodes.DynamicLifecycleSpec{
				Function:       lc.Name,
				EntityType:     lc.Entity,
				Verb:           targetVerb,
				IDKey:          lc.IDKey,
				ReasonKey:      lc.ReasonKey,
				ReasonRequired: lc.ReasonRequired,
			}, true
		}
	}
	return nodes.DynamicLifecycleSpec{}, false
}

package functions

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// LifecycleRequest is the payload of every lifecycle function: the id of the
// stored row the action moves. Functions whose action takes arguments (a
// rejection reason, a resolution) add them beside id.
type LifecycleRequest struct {
	ID string `json:"id"`
}

// Lifecycle describes a lifecycle function to the registry: the record type
// it moves and the payload it reads. A workflow's record-action node offers
// every described function as a verb of its entity type and builds the
// payload from this description, so a module declares it once, where it
// registers the function.
type Lifecycle struct {
	// Entity is the entity whose record the function moves, as a lowerCamel,
	// snake_case or PascalCase key ("budgetLine", "purchase_order",
	// "PurchaseOrder").
	Entity string
	// Verb names the action as a workflow offers it ("submit"). Empty derives
	// it from the function name without the entity's words: approveBudgetLine
	// on BudgetLine is "approve", markNoShow on Appointment "mark_no_show".
	Verb string
	// IDKey is the payload field that carries the record id; empty is "id".
	IDKey string
	// ReasonKey is the payload field that carries the reason, resolution or
	// comment the caller may give; empty when the function takes none.
	ReasonKey string
	// ReasonRequired reports that the function refuses to act without the
	// reason (a rejection).
	ReasonRequired bool
	// ActionKey and Actions describe one function that performs several
	// actions told apart by the payload field ActionKey (approvePurchaseOrder
	// with action submit, approve, ...). Each action is one verb.
	ActionKey string
	Actions   []string
}

// LifecycleFunction is a registered lifecycle function as the registry
// reports it: Entity is the entity name ("BudgetLine"), Verb the action name
// (empty when Actions names them), IDKey always set.
type LifecycleFunction struct {
	Name           string
	Entity         string
	Verb           string
	IDKey          string
	ReasonKey      string
	ReasonRequired bool
	ActionKey      string
	Actions        []string
}

// WithLifecycle describes a function registered with RegisterTyped or
// RegisterFunc as a lifecycle function (see Lifecycle). Functions registered
// with RegisterMapLifecycle are described by it already.
func WithLifecycle(lifecycle Lifecycle) RegistryOption {
	return func(c *registrationConfig) {
		copied := lifecycle
		c.lifecycle = &copied
	}
}

// RegisterMapLifecycle registers a lifecycle function over the stored entity
// named by entityKey (lowerCamel, "budgetLine" for BudgetLine): it takes
// {"id"}, runs fn on the stored row, and persists what fn changed through the
// entity's registered CRUD service.
func RegisterMapLifecycle(
	r *Registry,
	name string,
	entityKey string,
	resource string,
	action string,
	fn func(ctx context.Context, data map[string]any) error,
) {
	registerMapLifecycle(r, name, entityKey, resource, action, pluginkit.ServiceDeps{}, nil, fn)
}

// RegisterMapLifecycleWithDeps is RegisterMapLifecycle loading and persisting
// the row through deps.CRUD instead of the entity's CRUD service.
func RegisterMapLifecycleWithDeps(
	r *Registry,
	name string,
	entityKey string,
	resource string,
	action string,
	deps pluginkit.ServiceDeps,
	fn func(ctx context.Context, data map[string]any) error,
) {
	registerMapLifecycle(r, name, entityKey, resource, action, deps, nil, fn)
}

// RegisterMapLifecycleLocked is RegisterMapLifecycle run in one transaction
// with the stored row locked (see crud.ApplyEntityActionLocked). Use it for
// review actions that compete for the same From status, such as approve and
// reject. lock supplies only the transaction manager and CRUD capability;
// persistence resolves exactly as in RegisterMapLifecycle.
func RegisterMapLifecycleLocked(
	r *Registry,
	name string,
	entityKey string,
	resource string,
	action string,
	lock pluginkit.ServiceDeps,
	fn func(ctx context.Context, data map[string]any) error,
) {
	registerMapLifecycle(r, name, entityKey, resource, action, pluginkit.ServiceDeps{}, &lock, fn)
}

func registerMapLifecycle(
	r *Registry,
	name string,
	entityKey string,
	resource string,
	action string,
	deps pluginkit.ServiceDeps,
	lock *pluginkit.ServiceDeps,
	fn func(ctx context.Context, data map[string]any) error,
) {
	entityName := lifecycleEntityName(entityKey)
	actionName := strings.ToLower(strings.TrimSpace(name))
	RegisterTyped(r, name, func(ctx context.Context, req LifecycleRequest) (map[string]any, error) {
		cfg := crud.ApplyActionConfig{
			EntityName:    entityName,
			DefaultAction: actionName,
			CRUD:          deps.CRUD,
			Actions: map[string]crud.ActionFunc{
				actionName: fn,
			},
		}
		if lock != nil {
			return crud.ApplyEntityActionLocked(ctx, *lock, cfg, req.ID, actionName)
		}
		return crud.ApplyEntityAction(ctx, cfg, req.ID, actionName)
	}, WithPermission(resource, action), WithLifecycle(Lifecycle{Entity: entityKey}))
}

// recordLifecycleLocked stores the description of a lifecycle function; the
// caller holds r.mu.
func (r *Registry) recordLifecycleLocked(name string, lifecycle Lifecycle) {
	if r.lifecycles == nil {
		r.lifecycles = make(map[string]LifecycleFunction)
	}
	r.lifecycles[name] = lifecycle.function(name)
}

// function resolves the description of the function called name: the entity
// name, the verb and the id key.
func (l Lifecycle) function(name string) LifecycleFunction {
	entity := lifecycleEntityName(l.Entity)
	out := LifecycleFunction{
		Name:           name,
		Entity:         entity,
		IDKey:          strings.TrimSpace(l.IDKey),
		ReasonKey:      strings.TrimSpace(l.ReasonKey),
		ReasonRequired: l.ReasonRequired && strings.TrimSpace(l.ReasonKey) != "",
		ActionKey:      strings.TrimSpace(l.ActionKey),
	}
	if out.IDKey == "" {
		out.IDKey = "id"
	}
	if out.ActionKey != "" {
		for _, action := range l.Actions {
			if action = strings.ToLower(strings.TrimSpace(action)); action != "" {
				out.Actions = append(out.Actions, action)
			}
		}
		slices.Sort(out.Actions)
		out.Actions = slices.Compact(out.Actions)
		return out
	}
	out.Verb = strings.ToLower(strings.TrimSpace(l.Verb))
	if out.Verb == "" {
		out.Verb = LifecycleVerb(name, entity)
	}
	return out
}

// LifecycleFunctions returns every lifecycle function registered, sorted by
// name.
func (r *Registry) LifecycleFunctions() []LifecycleFunction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]LifecycleFunction, 0, len(r.lifecycles))
	for _, fn := range r.lifecycles {
		fn.Actions = slices.Clone(fn.Actions)
		out = append(out, fn)
	}
	slices.SortFunc(out, func(a, b LifecycleFunction) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// LifecycleEntities returns, per lifecycle function, the entity whose status
// it moves.
func (r *Registry) LifecycleEntities() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.lifecycles))
	for name, fn := range r.lifecycles {
		out[name] = fn.Entity
	}
	return out
}

// LifecycleVerb is the action name of a lifecycle function as a workflow
// offers it: the words of the function name that are not the entity's
// words, in snake_case. approveBudgetLine on BudgetLine is "approve",
// redeemTicket on IssuedTicket "redeem", markNoShow on Appointment
// "mark_no_show", activateMembership on Member "activate" (a word that
// begins with an entity word of four letters or more is the entity's). A
// function named only by its entity keeps its whole name.
func LifecycleVerb(function, entity string) string {
	words := splitWords(function)
	entityWords := splitWords(entity)
	var verb []string
	for _, word := range words {
		if !isEntityWord(word, entityWords) {
			verb = append(verb, word)
		}
	}
	if len(verb) == 0 {
		verb = words
	}
	return strings.Join(verb, "_")
}

func isEntityWord(word string, entityWords []string) bool {
	for _, entityWord := range entityWords {
		if word == entityWord || (len(entityWord) >= 4 && strings.HasPrefix(word, entityWord)) {
			return true
		}
	}
	return false
}

// splitWords splits a camelCase, PascalCase or snake_case name into its
// lower-case words: "markReservationNoShow" is [mark reservation no show],
// "b2bContract" [b2b contract].
func splitWords(name string) []string {
	var words []string
	var current strings.Builder
	flush := func() {
		if current.Len() > 0 {
			words = append(words, strings.ToLower(current.String()))
			current.Reset()
		}
	}
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r == '_' || r == '-' || unicode.IsSpace(r):
			flush()
		case unicode.IsUpper(r):
			flush()
			current.WriteRune(r)
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return words
}

// lifecycleEntityName is the entity name of a lowerCamel or snake_case entity
// key: "budgetLine" and "budget_line" are both BudgetLine.
func lifecycleEntityName(entityKey string) string {
	var out strings.Builder
	upperNext := true
	for _, r := range strings.TrimSpace(entityKey) {
		if r == '_' || r == '-' || unicode.IsSpace(r) {
			upperNext = true
			continue
		}
		if upperNext {
			r = unicode.ToUpper(r)
			upperNext = false
		}
		out.WriteRune(r)
	}
	return out.String()
}

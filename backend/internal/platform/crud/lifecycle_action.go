package crud

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ActionFunc moves a copy of a stored entity row for one lifecycle action.
type ActionFunc func(ctx context.Context, data map[string]any) error

// ApplyActionConfig names the entity a lifecycle action moves and the actions
// it offers.
type ApplyActionConfig struct {
	EntityName    string // "PurchaseOrder"
	Actions       map[string]ActionFunc
	DefaultAction string
	// CRUD, when set, loads and persists the entity through the platform CRUD
	// port (no entity service hooks); otherwise the entity's registered CRUD
	// service is used.
	CRUD plugincaps.CRUDPort
}

// ApplyEntityAction loads the stored entity id, runs the named action on a
// copy of it, and persists the fields the action changed. The action always
// starts from the stored row: callers pass the id and the action's own
// arguments, never entity fields.
func ApplyEntityAction(
	ctx context.Context,
	cfg ApplyActionConfig,
	id string,
	action string,
) (map[string]any, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = strings.ToLower(strings.TrimSpace(cfg.DefaultAction))
	}
	fn, ok := cfg.Actions[action]
	if !ok || fn == nil {
		keys := make([]string, 0, len(cfg.Actions))
		for key := range cfg.Actions {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return nil, apperr.Validation(fmt.Sprintf("action must be one of: %s", strings.Join(keys, ", ")))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	persistence, err := resolveEntityPersistence(cfg)
	if err != nil {
		return nil, err
	}
	stored, err := persistence.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, apperr.NotFound(strings.TrimSpace(cfg.EntityName), id)
	}

	working := copyValue(stored).(map[string]any)
	if err := fn(ctx, working); err != nil {
		return nil, err
	}

	patch := changedFields(stored, working)
	if len(patch) == 0 {
		return working, nil
	}
	persisted, err := persistence.Update(WithLifecyclePersist(ctx), id, patch)
	if err != nil {
		return nil, err
	}
	if persisted == nil {
		return nil, apperr.Internal(strings.TrimSpace(cfg.EntityName)+" persistence returned no entity", nil)
	}
	// The raw CRUD port publishes nothing: the status move is published here,
	// in the action's transaction, as the entity's service would publish it.
	// Through the service (cfg.CRUD nil) its update already did.
	if cfg.CRUD != nil {
		if err := PublishStatusChange(ctx, strings.TrimSpace(cfg.EntityName), id, stored, persisted); err != nil {
			return nil, err
		}
	}
	return persisted, nil
}

type entityActionPersistence interface {
	Get(ctx context.Context, id string) (map[string]any, error)
	Update(ctx context.Context, id string, data map[string]any) (map[string]any, error)
}

type capabilityEntityPersistence struct {
	entityName string
	port       plugincaps.CRUDPort
}

func (p capabilityEntityPersistence) Get(ctx context.Context, id string) (map[string]any, error) {
	return p.port.Get(ctx, p.entityName, id)
}

func (p capabilityEntityPersistence) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return p.port.Update(ctx, p.entityName, id, data)
}

func resolveEntityPersistence(cfg ApplyActionConfig) (entityActionPersistence, error) {
	entityName := strings.TrimSpace(cfg.EntityName)
	if entityName == "" {
		return nil, apperr.Internal("lifecycle entity name is required", nil)
	}
	if cfg.CRUD != nil {
		return capabilityEntityPersistence{entityName: entityName, port: cfg.CRUD}, nil
	}
	svc := Get(entityName)
	if svc == nil {
		return nil, apperr.Internal(entityName+" has no registered CRUD service", nil)
	}
	return svc, nil
}

// copyValue is v with objects and lists of its own: an action that writes into
// the row's raw_payload must not change the stored row it is compared with.
func copyValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		if v == nil {
			return v
		}
		out := make(map[string]any, len(v)+4)
		for key, inside := range v {
			out[key] = copyValue(inside)
		}
		return out
	case []any:
		out := slices.Clone(v)
		for i := range out {
			out[i] = copyValue(out[i])
		}
		return out
	case []map[string]any:
		out := slices.Clone(v)
		for i := range out {
			out[i], _ = copyValue(out[i]).(map[string]any)
		}
		return out
	}
	return v
}

// changedFields returns only keys whose value the action changed relative to
// base, so persistence never rewrites untouched columns.
func changedFields(base, working map[string]any) map[string]any {
	out := make(map[string]any, len(working))
	for k, v := range working {
		if old, ok := base[k]; ok && fmt.Sprint(old) == fmt.Sprint(v) {
			continue
		}
		out[k] = v
	}
	return out
}

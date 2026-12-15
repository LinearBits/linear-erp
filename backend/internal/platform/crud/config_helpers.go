package crud

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func EntityConfigFor(entityName, module string) EntityConfig {
	cfg := EntityConfig{
		EntityName: entityName,
		Module:     module,
	}
	if def, ok := entityregistry.Get(entityName); ok {
		cfg.DefaultStatus = def.DefaultStatus
		cfg.Validators = RequireFields(def.RequiredFields...)
		if len(def.AllowedStatuses) > 0 {
			allowed := make(map[string]struct{}, len(def.AllowedStatuses))
			for _, status := range def.AllowedStatuses {
				allowed[strings.ToLower(strings.TrimSpace(status))] = struct{}{}
			}
			cfg.Validators = append(cfg.Validators, CustomValidator{Fn: func(_ context.Context, data map[string]any) error {
				status := strings.ToLower(strings.TrimSpace(Stringify(data["status"])))
				if status == "" {
					return nil
				}
				if _, ok := allowed[status]; !ok {
					return apperr.Validation("invalid status")
				}
				data["status"] = status
				return nil
			}})
		}
	}
	return cfg
}

func RevisionedEntityConfigFor(entityName, module string) EntityConfig {
	cfg := EntityConfigFor(entityName, module)
	cfg.EnableRevision = true
	return cfg
}

func UpdateHookFromHook(hook Hook) UpdateHook {
	if hook == nil {
		return nil
	}
	return func(ctx context.Context, _ string, data map[string]any) error {
		return hook(ctx, data)
	}
}

func EntityConfigWithHooks(entityName, module string, beforeCreate, beforeUpdate Hook) EntityConfig {
	cfg := EntityConfigFor(entityName, module)
	cfg.BeforeCreate = beforeCreate
	cfg.BeforeUpdate = UpdateHookFromHook(beforeUpdate)
	return cfg
}

// EntityConfigWithNormalizers wires create/update canonicalization that runs
// before generic validation (preferred for Normalize* domain validators).
func EntityConfigWithNormalizers(entityName, module string, normalizeCreate, normalizeUpdate Hook) EntityConfig {
	cfg := EntityConfigFor(entityName, module)
	cfg.NormalizeCreate = normalizeCreate
	cfg.NormalizeUpdate = UpdateHookFromHook(normalizeUpdate)
	return cfg
}

func NewEntityService(entityName, module string, deps pluginkit.ServiceDeps) *CompositeService {
	return NewCompositeServiceFromDeps(EntityConfigFor(entityName, module), deps)
}

func RegisterConfiguredEntity(cfg EntityConfig, deps pluginkit.ServiceDeps) *CompositeService {
	svc := NewCompositeServiceFromDeps(cfg, deps)
	Register(cfg.EntityName, svc)
	return svc
}

func RegisterEntity(entityName, module string, deps pluginkit.ServiceDeps) *CompositeService {
	return RegisterConfiguredEntity(EntityConfigFor(entityName, module), deps)
}

func RegisterEntityWithNormalizers(
	entityName, module string,
	deps pluginkit.ServiceDeps,
	normalizeCreate, normalizeUpdate Hook,
) *CompositeService {
	return RegisterConfiguredEntity(EntityConfigWithNormalizers(entityName, module, normalizeCreate, normalizeUpdate), deps)
}

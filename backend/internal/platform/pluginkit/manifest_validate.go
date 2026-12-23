package pluginkit

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/extensions"
)

func allowedCatalogStatuses() []string {
	allowed := make([]string, 0, len(CatalogStatusValues))
	for status := range CatalogStatusValues {
		allowed = append(allowed, status)
	}
	sort.Strings(allowed)
	return allowed
}

func validateDependsOnVersions(m Manifest, seenDep map[string]struct{}) error {
	keys := make([]string, 0, len(m.DependsOnVersion))
	for depID := range m.DependsOnVersion {
		keys = append(keys, depID)
	}
	sort.Strings(keys)

	for _, depID := range keys {
		ver := m.DependsOnVersion[depID]
		if _, declared := seenDep[depID]; !declared {
			return fmt.Errorf("plugin %q: DependsOnVersion references %q which is not in DependsOn", m.ID, depID)
		}
		if ver == "" {
			// Empty version string imposes no constraint; omit the key instead.
			return fmt.Errorf("plugin %q: DependsOnVersion[%q] must not be empty (omit the key instead)", m.ID, depID)
		}
		if !semverPattern.MatchString(ver) {
			return fmt.Errorf("plugin %q: DependsOnVersion[%q] = %q is not a valid semver", m.ID, depID, ver)
		}
	}
	return nil
}

func validateManifestCommands(m Manifest) error {
	seen := make(map[string]struct{}, len(m.Commands))
	for i, cmd := range m.Commands {
		name := cmd.Name
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("plugin %q: Commands[%d]: Name is required", m.ID, i)
		}
		if strings.TrimSpace(name) != name {
			return fmt.Errorf("plugin %q: Commands[%d]: Name %q must not have surrounding whitespace", m.ID, i, name)
		}
		if _, dup := seen[name]; dup {
			return fmt.Errorf("plugin %q: duplicate command %q", m.ID, name)
		}
		seen[name] = struct{}{}
		if err := validateCommandPermission(m.ID, name, cmd.RequiredPermission); err != nil {
			return err
		}
	}
	return nil
}

func validateCommandPermission(pluginID, commandName, permission string) error {
	if permission == "" {
		return nil
	}
	if strings.TrimSpace(permission) != permission {
		return fmt.Errorf("plugin %q: command %q RequiredPermission %q must not have surrounding whitespace", pluginID, commandName, permission)
	}
	parts := strings.Split(permission, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("plugin %q: command %q RequiredPermission %q must use Resource:action", pluginID, commandName, permission)
	}
	if strings.TrimSpace(parts[0]) != parts[0] || strings.TrimSpace(parts[1]) != parts[1] {
		return fmt.Errorf("plugin %q: command %q RequiredPermission %q must not contain whitespace around resource or action", pluginID, commandName, permission)
	}
	return nil
}

func validateConfigSchema(m Manifest) error {
	seen := make(map[string]struct{}, len(m.ConfigSchema))
	for i, field := range m.ConfigSchema {
		if strings.TrimSpace(field.Key) == "" {
			return fmt.Errorf("plugin %q: ConfigSchema[%d]: Key is required", m.ID, i)
		}
		if strings.TrimSpace(field.Key) != field.Key {
			return fmt.Errorf("plugin %q: ConfigSchema[%d] Key %q must not have surrounding whitespace", m.ID, i, field.Key)
		}
		if _, dup := seen[field.Key]; dup {
			return fmt.Errorf("plugin %q: duplicate ConfigSchema key %q", m.ID, field.Key)
		}
		seen[field.Key] = struct{}{}
		switch field.Type {
		case "string", "int", "bool", "url", "secret":
			// valid
		case "":
			// Empty Type makes form generation and boot validation impossible. (be-plugin-004)
			return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Type is required (string|int|bool|url|secret)", m.ID, i, field.Key)
		default:
			return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Type %q is not valid (string|int|bool|url|secret)", m.ID, i, field.Key, field.Type)
		}
		if err := validateConfigDefault(m.ID, i, field); err != nil {
			return err
		}
	}
	return nil
}

func validateConfigDefault(pluginID string, index int, field ConfigSchemaField) error {
	if field.Default == "" {
		return nil
	}
	if strings.TrimSpace(field.Default) != field.Default {
		return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Default must not have surrounding whitespace", pluginID, index, field.Key)
	}
	switch field.Type {
	case "int":
		if _, err := strconv.Atoi(field.Default); err != nil {
			return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Default %q is not a valid int", pluginID, index, field.Key, field.Default)
		}
	case "bool":
		if _, err := strconv.ParseBool(field.Default); err != nil {
			return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Default %q is not a valid bool", pluginID, index, field.Key, field.Default)
		}
	case "url":
		parsed, err := url.Parse(field.Default)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return fmt.Errorf("plugin %q: ConfigSchema[%d] %q: Default %q is not a valid absolute URL", pluginID, index, field.Key, field.Default)
		}
	}
	return nil
}

func validateManifestEntities(m Manifest) error {
	seenEntity := make(map[string]struct{}, len(m.Entities))
	for _, entity := range m.Entities {
		if strings.TrimSpace(entity.Name) == "" || strings.TrimSpace(entity.Table) == "" {
			return fmt.Errorf("plugin %q: entity needs both Name and Table", m.ID)
		}
		if strings.TrimSpace(entity.Name) != entity.Name {
			return fmt.Errorf("plugin %q: entity name %q must not have surrounding whitespace", m.ID, entity.Name)
		}
		if strings.TrimSpace(entity.Table) != entity.Table {
			return fmt.Errorf("plugin %q: entity %q table %q must not have surrounding whitespace", m.ID, entity.Name, entity.Table)
		}
		if strings.TrimSpace(entity.Schema) != entity.Schema {
			return fmt.Errorf("plugin %q: entity %q schema %q must not have surrounding whitespace", m.ID, entity.Name, entity.Schema)
		}
		// Normalized so "TipPool"/"tip_pool" don't both map to one host owner key.
		key := normalizeEntityKey(entity.Name)
		if _, dup := seenEntity[key]; dup {
			return fmt.Errorf("plugin %q: duplicate entity %q", m.ID, entity.Name)
		}
		seenEntity[key] = struct{}{}

		if err := validateEntityFieldList(m.ID, entity.Name, "RestrictedFields", entity.RestrictedFields); err != nil {
			return err
		}
		if err := validateEntityFieldList(m.ID, entity.Name, "AllowedFilterFields", entity.AllowedFilterFields); err != nil {
			return err
		}
		if err := validateEntityFieldList(m.ID, entity.Name, "AllowedSortFields", entity.AllowedSortFields); err != nil {
			return err
		}
	}
	return nil
}

func validateEntityFieldList(pluginID, entityName, fieldName string, fields []string) error {
	seen := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field) == "" {
			return fmt.Errorf("plugin %q: entity %q %s contains empty field", pluginID, entityName, fieldName)
		}
		if strings.TrimSpace(field) != field {
			return fmt.Errorf("plugin %q: entity %q %s field %q must not have surrounding whitespace", pluginID, entityName, fieldName, field)
		}
		if _, dup := seen[field]; dup {
			return fmt.Errorf("plugin %q: entity %q %s duplicate field %q", pluginID, entityName, fieldName, field)
		}
		seen[field] = struct{}{}
	}
	return nil
}

// validateManifestExtends checks the plugin's extension points. A plugin's own
// entities have their own hooks (crud.EntityConfig).
func validateManifestExtends(m Manifest) error {
	if err := extensions.ValidateDeclarations(m.Extends); err != nil {
		return fmt.Errorf("plugin %q: %w", m.ID, err)
	}
	for _, d := range m.Extends {
		for _, entity := range m.Entities {
			if normalizeEntityKey(entity.Name) == d.Entity {
				return fmt.Errorf("plugin %q: extends its own entity %q; use the entity's own hooks", m.ID, d.Entity)
			}
		}
	}
	return nil
}

func validateManifestEvents(m Manifest) error {
	if err := validateEventList(m.ID, "Publishes", m.Events.Publishes, false); err != nil {
		return err
	}
	if err := validateEventList(m.ID, "Subscribes", m.Events.Subscribes, true); err != nil {
		return err
	}
	return nil
}

func validateEventList(pluginID, field string, events []string, allowWildcard bool) error {
	seen := make(map[string]struct{}, len(events))
	for _, event := range events {
		if strings.TrimSpace(event) == "" {
			return fmt.Errorf("plugin %q: Events.%s contains empty event", pluginID, field)
		}
		if strings.TrimSpace(event) != event {
			return fmt.Errorf("plugin %q: Events.%s event %q must not have surrounding whitespace", pluginID, field, event)
		}
		if event == "*" && !allowWildcard {
			return fmt.Errorf("plugin %q: Events.%s cannot use wildcard", pluginID, field)
		}
		if _, dup := seen[event]; dup {
			return fmt.Errorf("plugin %q: Events.%s duplicate event %q", pluginID, field, event)
		}
		seen[event] = struct{}{}
	}
	return nil
}

func validateManifestPermissions(m Manifest) error {
	for _, permission := range m.Permissions {
		resource := permission.Resource
		if strings.TrimSpace(resource) == "" {
			return fmt.Errorf("plugin %q: permission with empty resource", m.ID)
		}
		if strings.TrimSpace(resource) != resource {
			return fmt.Errorf("plugin %q: permission resource %q must not have surrounding whitespace", m.ID, resource)
		}
		if len(permission.Actions) == 0 {
			return fmt.Errorf("plugin %q: permission %q declares no actions", m.ID, resource)
		}
		seenActions := make(map[string]struct{}, len(permission.Actions))
		for _, action := range permission.Actions {
			if strings.TrimSpace(action) == "" {
				return fmt.Errorf("plugin %q: permission %q action must not be empty", m.ID, resource)
			}
			if strings.TrimSpace(action) != action {
				return fmt.Errorf("plugin %q: permission %q action %q must not have surrounding whitespace", m.ID, resource, action)
			}
			if _, dup := seenActions[action]; dup {
				return fmt.Errorf("plugin %q: permission %q duplicate action %q", m.ID, resource, action)
			}
			seenActions[action] = struct{}{}
		}
	}
	return nil
}

func validateManifestDependencyRefs(m Manifest) (map[string]struct{}, error) {
	seenDep := make(map[string]struct{}, len(m.DependsOn))
	for _, dep := range m.DependsOn {
		if err := validatePluginRef(m.ID, "dependency", dep); err != nil {
			return nil, err
		}
		if dep == m.ID {
			return nil, fmt.Errorf("plugin %q: cannot depend on itself", m.ID)
		}
		if _, dup := seenDep[dep]; dup {
			return nil, fmt.Errorf("plugin %q: duplicate dependency %q", m.ID, dep)
		}
		seenDep[dep] = struct{}{}
	}

	seenConflict := make(map[string]struct{}, len(m.Conflicts))
	for _, conflict := range m.Conflicts {
		if err := validatePluginRef(m.ID, "conflict", conflict); err != nil {
			return nil, err
		}
		if conflict == m.ID {
			return nil, fmt.Errorf("plugin %q: cannot conflict with itself", m.ID)
		}
		if _, dup := seenConflict[conflict]; dup {
			return nil, fmt.Errorf("plugin %q: duplicate conflict %q in Conflicts", m.ID, conflict)
		}
		seenConflict[conflict] = struct{}{}
	}
	return seenDep, nil
}

func validatePluginRef(pluginID, field, ref string) error {
	if strings.TrimSpace(ref) == "" {
		return fmt.Errorf("plugin %q: %s plugin id must not be empty", pluginID, field)
	}
	if strings.TrimSpace(ref) != ref {
		return fmt.Errorf("plugin %q: %s plugin id %q must not have surrounding whitespace", pluginID, field, ref)
	}
	if !idPattern.MatchString(ref) {
		return fmt.Errorf("plugin %q: %s plugin id %q must match %s", pluginID, field, ref, idPattern.String())
	}
	return nil
}

func validateCapabilityList(pluginID, field string, caps []Capability) error {
	seen := make(map[string]struct{}, len(caps))
	for _, cap := range caps {
		name := string(cap)
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("plugin %q: %s capability must not be empty", pluginID, field)
		}
		if strings.TrimSpace(name) != name {
			return fmt.Errorf("plugin %q: %s capability %q must not have surrounding whitespace", pluginID, field, name)
		}
		if _, dup := seen[name]; dup {
			return fmt.Errorf("plugin %q: duplicate capability %q in %s", pluginID, name, field)
		}
		seen[name] = struct{}{}
	}
	return nil
}

func validateManifestFunctions(m Manifest) error {
	seen := make(map[string]struct{}, len(m.Functions))
	for _, fn := range m.Functions {
		trimmed := strings.TrimSpace(fn)
		if trimmed == "" {
			return fmt.Errorf("plugin %q: function name must not be empty", m.ID)
		}
		if trimmed != fn {
			return fmt.Errorf("plugin %q: function %q must not have surrounding whitespace", m.ID, fn)
		}
		if _, dup := seen[fn]; dup {
			return fmt.Errorf("plugin %q: duplicate function %q", m.ID, fn)
		}
		seen[fn] = struct{}{}
	}
	return nil
}

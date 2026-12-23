package authcore

import (
	"context"
	"maps"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
)

// hiddenAuditValue stands in for a value the reader's role does not show
// them, as in the log itself for the values it never keeps.
const hiddenAuditValue = "[redacted]"

// readableAuditEntry keeps the change log from telling what the record would
// not: an entry holds the old and new values of the record it is about, so a
// field hidden there is hidden here. That it changed, when and by whom stays.
func readableAuditEntry(ctx context.Context, entry map[string]any) map[string]any {
	changes, _ := entry["changes"].([]any)
	metadata, _ := entry["metadata"].(map[string]any)
	if len(changes) == 0 && len(metadata) == 0 {
		return entry
	}
	audited := scopeRecordString(entry, "entity_type")
	if audited == "" {
		if len(HiddenFields(ctx)) == 0 {
			return entry
		}
		// Nothing says whose fields these are.
		return withoutFields(entry, []string{"changes", "metadata"})
	}
	names := make(map[string]any, len(changes)+len(metadata))
	for _, change := range changes {
		if change, ok := change.(map[string]any); ok {
			names[scopeRecordString(change, "field")] = true
		}
	}
	for name := range metadata {
		names[name] = true
	}
	readable := StripReadRestrictedFields(ctx, audited, names)
	if _, custom := names[customfields.Column]; !custom && len(readable) == len(names) {
		return entry
	}
	shown := func(name string, value any) any {
		if _, ok := readable[name]; !ok {
			return hiddenAuditValue
		}
		if name == customfields.Column {
			return StripReadRestrictedFields(ctx, audited, map[string]any{name: value})[name]
		}
		return value
	}
	out := maps.Clone(entry)
	kept := make([]any, len(changes))
	for i, raw := range changes {
		kept[i] = raw
		change, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		change = maps.Clone(change)
		for _, side := range []string{"old_value", "new_value"} {
			if change[side] != nil {
				change[side] = shown(scopeRecordString(change, "field"), change[side])
			}
		}
		kept[i] = change
	}
	out["changes"] = kept
	if metadata != nil {
		out["metadata"] = maps.Clone(metadata)
		for name, value := range metadata {
			out["metadata"].(map[string]any)[name] = shown(name, value)
		}
	}
	return out
}

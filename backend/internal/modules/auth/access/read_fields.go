package access

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ReadableFields projects bespoke directory queries with the same field policy as CRUD.
func ReadableFields(ctx context.Context, entity string, fields ...string) []string {
	probe := make(map[string]any, len(fields))
	for _, field := range fields {
		probe[field] = true
	}
	visible := authcore.StripReadRestrictedFields(ctx, entity, probe)
	allowed := make([]string, 0, len(visible))
	for _, field := range fields {
		if _, ok := visible[field]; ok {
			allowed = append(allowed, field)
		}
	}
	return allowed
}

func ReadableDirectoryFields(ctx context.Context, entity string, fields ...string) []string {
	if !authcore.HasPermissionCtx(plugincaps.WithSilentPermissionCheck(ctx), entity, authcore.ActionView) {
		return []string{}
	}
	return ReadableFields(ctx, entity, fields...)
}

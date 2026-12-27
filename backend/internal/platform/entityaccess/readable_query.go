package entityaccess

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// UnreadableFields returns the named fields the caller's role may not read
// (field permissions, employee pay), as the row redaction would drop them.
func (s *Service) UnreadableFields(ctx context.Context, entity string, fields []string) map[string]bool {
	probe := make(map[string]any, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			probe[field] = true
		}
	}
	if len(probe) == 0 {
		return nil
	}
	readable := s.Readable(ctx, entity, probe)
	hidden := make(map[string]bool)
	for field := range probe {
		if _, ok := readable[field]; !ok {
			hidden[field] = true
		}
	}
	return hidden
}

// FilterFields lists, in a fixed order, the fields the client's filters
// test: the keys of the request, before the server adds its own (data scope,
// soft delete, projection). A JSON path key (metadata->>'sku') tests its
// column and the record field of that name. tenant_id and company_id are left out when the session carries one:
// the repository replaces what the client sent with the session's
// (tenant.EnforceTenantScope), so the key tests nothing.
func FilterFields(ctx context.Context, filters map[string]any) []string {
	scope := tenant.FromContext(ctx)
	fields := make([]string, 0, len(filters))
	for _, key := range slices.Sorted(maps.Keys(filters)) {
		field, jsonKey, isPath := strings.Cut(key, "->>")
		field = strings.TrimSpace(field)
		if (field == "tenant_id" && scope.TenantID != "") || (field == "company_id" && scope.CompanyID != "") {
			continue
		}
		fields = append(fields, field)
		// raw_payload->>'salary' tests the record's own salary field: a role
		// that may not read salary may not filter on its JSON copy either.
		if jsonKey = strings.Trim(strings.TrimSpace(jsonKey), "'"); isPath && jsonKey != "" {
			fields = append(fields, jsonKey)
			if field == customfields.Column {
				fields = append(fields, customfields.Prefix+jsonKey)
			}
		}
	}
	return fields
}

// CheckReadableQuery refuses a client's filters and sort field that test a
// field the caller's role may not read: which rows come back, and in what
// order, says what the field holds.
func (s *Service) CheckReadableQuery(ctx context.Context, entity string, filters map[string]any, sortField string) error {
	filtered := FilterFields(ctx, filters)
	hidden := s.UnreadableFields(ctx, entity, append(slices.Clone(filtered), sortField))
	for _, field := range filtered {
		if hidden[field] {
			return apperr.Forbidden(fmt.Sprintf("filter field %q is not available to your role", field))
		}
	}
	if hidden[sortField] {
		return apperr.Forbidden(fmt.Sprintf("sort field %q is not available to your role", sortField))
	}
	return nil
}

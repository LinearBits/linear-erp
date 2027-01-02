package entityaccess

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// revisionSnapshotColumns hold a copy of the revised record, before and after.
var revisionSnapshotColumns = []string{"previous_data", "new_data"}

// isRevisionEntity reports the generic entity that lists record revisions.
func isRevisionEntity(entity string) bool {
	key := entitypolicy.NormalizeEntity(entity)
	return key == "entityrevisions" || key == "entityrevision"
}

// revisedRecordReadable reports whether the caller may read the record a
// revision copies: its snapshots are that record, so a revision of an entity
// the caller may not view, or of a record outside their data scope for it, is
// not theirs to read through the revisions list.
func (s *Service) revisedRecordReadable(ctx context.Context, row map[string]any) bool {
	revised, _ := row["entity_name"].(string)
	if strings.TrimSpace(revised) == "" {
		return true
	}
	if CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), s.auth, revised, plugincaps.ActionView) != nil {
		return false
	}
	for _, col := range []string{"new_data", "previous_data"} {
		if snapshot, ok := row[col].(map[string]any); ok && len(snapshot) > 0 {
			return s.auth.PassesDataScope(ctx, revised, snapshot)
		}
	}
	return true
}

// readableRevisionRow applies the field rules of the revised entity to a
// revision row read through the generic entity API: its snapshots are whole
// copies of that record (an employee's pay and bank details among them), and
// its list of changed fields names them. Whoever may not read a field of the
// record does not read it here either. The row is copied before it changes.
func (s *Service) readableRevisionRow(ctx context.Context, row map[string]any) map[string]any {
	revised, _ := row["entity_name"].(string)
	if strings.TrimSpace(revised) == "" || row == nil {
		return row
	}
	out := make(map[string]any, len(row))
	for k, v := range row {
		out[k] = v
	}
	// The record's identity decides the "own record" exemptions: the changed
	// fields are judged as fields of the same record.
	identity := map[string]any{}
	for _, col := range revisionSnapshotColumns {
		snapshot, ok := out[col].(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"id", "user_id"} {
			if _, seen := identity[key]; !seen && snapshot[key] != nil {
				identity[key] = snapshot[key]
			}
		}
		out[col] = s.auth.StripReadRestrictedFields(ctx, revised, snapshot)
	}
	if fields, ok := out["changed_fields"].([]any); ok {
		out["changed_fields"] = s.ReadableFieldNames(ctx, revised, identity, fields)
	}
	return out
}

// ReadableFieldNames returns the names in fields that the caller may read on
// the record of entity identified by identity (its id and user_id, when
// known). A revision's list of changed fields goes through it, so a reader
// who may not see a salary is not told that it changed.
func (s *Service) ReadableFieldNames(ctx context.Context, entity string, identity map[string]any, fields []any) []any {
	if len(fields) == 0 {
		return fields
	}
	probe := make(map[string]any, len(fields)+len(identity))
	for _, field := range fields {
		if name, ok := field.(string); ok {
			probe[name] = true
		}
	}
	for key, value := range identity {
		probe[key] = value
	}
	readable := s.auth.StripReadRestrictedFields(ctx, entity, probe)
	out := make([]any, 0, len(fields))
	for _, field := range fields {
		name, ok := field.(string)
		if !ok {
			continue
		}
		if _, kept := readable[name]; kept {
			out = append(out, field)
		}
	}
	return out
}

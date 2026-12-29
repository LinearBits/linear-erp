package service

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The catalog's own write paths (bulk update, history rollback, imports)
// call the services directly, past the entity API that applies the
// role's field permissions and data scope; they apply them here.

// requireWritable refuses data holding a field the caller's role may not
// write on entity for action: a bulk or imported change is refused whole
// rather than applied in part.
func (s *DefaultService) requireWritable(ctx context.Context, entity string, data map[string]any, action string) error {
	if s.authz == nil || len(data) == 0 {
		return nil
	}
	allowed := s.authz.StripUnpermittedFields(ctx, entity, maps.Clone(data), action)
	var refused []string
	for field := range data {
		if _, ok := allowed[field]; !ok {
			refused = append(refused, field)
		}
	}
	sent, _ := data[customfields.Column].(map[string]any)
	kept, _ := allowed[customfields.Column].(map[string]any)
	for key := range sent {
		if _, ok := kept[key]; !ok && allowed[customfields.Column] != nil {
			refused = append(refused, customfields.Prefix+key)
		}
	}
	if len(refused) == 0 {
		return nil
	}
	slices.Sort(refused)
	return apperr.Forbidden("your role may not change " + strings.Join(refused, ", "))
}

// inDataScope reports whether row is within the caller's data scope.
func (s *DefaultService) inDataScope(ctx context.Context, entity string, row map[string]any) bool {
	return row != nil && (s.authz == nil || s.authz.PassesDataScope(ctx, entity, row))
}

// readableHistory removes from a history entry what the caller may not read
// of the record it revised: its snapshots are whole copies of the row, and
// its changed fields name the hidden ones too.
func (s *DefaultService) readableHistory(ctx context.Context, item types.ProductEditHistory) types.ProductEditHistory {
	if s.authz == nil {
		return item
	}
	entity := "Product"
	if item.VariantID != "" {
		entity = "ProductVariant"
	}
	item.PreviousData = s.readableSnapshot(ctx, entity, item.PreviousData)
	item.NewData = s.readableSnapshot(ctx, entity, item.NewData)
	probe := make(map[string]any, len(item.ChangedFields))
	for _, f := range item.ChangedFields {
		probe[f] = true
	}
	visible := s.authz.StripReadRestrictedFields(ctx, entity, probe)
	kept := make([]string, 0, len(item.ChangedFields))
	for _, f := range item.ChangedFields {
		if _, ok := visible[f]; ok {
			kept = append(kept, f)
		}
	}
	item.ChangedFields = kept
	return item
}

func (s *DefaultService) readableSnapshot(ctx context.Context, entity string, raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return raw
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil
	}
	out, err := json.Marshal(s.authz.StripReadRestrictedFields(ctx, entity, row))
	if err != nil {
		return nil
	}
	return out
}

// rollbackSystemFields are not restored by a rollback (crud.Rollback skips them).
var rollbackSystemFields = map[string]bool{
	"id": true, "tenant_id": true, "company_id": true, "created_at": true, "updated_at": true, "deleted_at": true, "version": true,
}

// requireRollbackAllowed refuses rolling back revision rev of entity unless
// the caller may edit it, it is in the caller's data scope, and the role may
// write every field the rollback would change.
func (s *DefaultService) requireRollbackAllowed(ctx context.Context, entity string, rev types.EntityRevision) error {
	resource := strings.ToLower(entity)
	if s.authz != nil {
		if err := s.authz.CheckPermission(ctx, resource, plugincaps.ActionEdit); err != nil {
			return apperr.Forbidden("insufficient permissions to roll back product history")
		}
	}
	current, err := s.repo.Get(ctx, entity, rev.EntityID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if !s.inDataScope(ctx, entity, current) {
		return apperr.NotFound("Revision", rev.ID)
	}
	var previous map[string]any
	if len(rev.PreviousData) > 0 {
		if err := json.Unmarshal(rev.PreviousData, &previous); err != nil {
			return apperr.Internal("decode revision snapshot for rollback check", err)
		}
	}
	changes := map[string]any{}
	for field, value := range previous {
		if !rollbackSystemFields[field] && !sameValue(current[field], value) {
			changes[field] = value
		}
	}
	return s.requireWritable(ctx, entity, changes, plugincaps.ActionEdit)
}

// sameValue compares a stored value with its snapshot copy: numbers by value,
// the rest by their JSON form.
func sameValue(a, b any) bool {
	if fa, ok := conv.AsFloat64(a); ok {
		if fb, ok := conv.AsFloat64(b); ok {
			return fa == fb
		}
	}
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

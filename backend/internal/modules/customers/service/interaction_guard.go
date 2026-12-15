package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type interactionDomainKey struct{}

func withInteractionDomainWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, interactionDomainKey{}, true)
}

func interactionDomainWrite(ctx context.Context) bool {
	ok, _ := ctx.Value(interactionDomainKey{}).(bool)
	return ok
}

var (
	interactionChannels = map[string]struct{}{
		"call": {}, "email": {}, "sms": {}, "whatsapp": {}, "visit": {}, "meeting": {}, "support": {}, "note": {}, "other": {},
	}
	interactionDirections = map[string]struct{}{
		"inbound": {}, "outbound": {}, "internal": {},
	}
	interactionEntities = map[string]struct{}{
		"customer": {}, "employee": {}, "supplier": {},
	}
)

func newInteractionService(deps pluginkit.ServiceDeps) *crud.BaseService[types.CustomerInteraction] {
	cfg := crud.EntityConfigFor("CustomerInteraction", "customers")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = normalizeInteractionCreate
	cfg.NormalizeUpdate = rejectInteractionUpdate
	cfg.BeforeDelete = rejectInteractionDelete
	return crud.NewBaseServiceFromDeps[types.CustomerInteraction](cfg, deps)
}

func normalizeInteractionCreate(ctx context.Context, data map[string]any) error {
	if !interactionDomainWrite(ctx) {
		return interactionWriteForbidden()
	}
	if data == nil {
		return apperr.Validation("interaction data is required")
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("an interaction has no status")
	}
	entityType := strings.ToLower(strings.TrimSpace(conv.AsString(data["entity_type"])))
	if _, ok := interactionEntities[entityType]; !ok {
		return apperr.Validation("entity_type must be customer, employee, or supplier")
	}
	data["entity_type"] = entityType
	if strings.TrimSpace(conv.AsString(data["entity_id"])) == "" {
		return apperr.Validation("entity_id is required")
	}
	data["entity_id"] = strings.TrimSpace(conv.AsString(data["entity_id"]))
	if err := normalizeInteractionChoice(data, "channel", interactionChannels, "note", "channel must be call, email, sms, whatsapp, visit, meeting, support, note, or other"); err != nil {
		return err
	}
	return normalizeInteractionChoice(data, "direction", interactionDirections, "outbound", "direction must be inbound, outbound, or internal")
}

func normalizeInteractionChoice(data map[string]any, field string, allowed map[string]struct{}, fallback, message string) error {
	raw := strings.ToLower(strings.TrimSpace(conv.AsString(data[field])))
	if raw == "" {
		data[field] = fallback
		return nil
	}
	if _, ok := allowed[raw]; !ok {
		return apperr.Validation(message)
	}
	data[field] = raw
	return nil
}

func rejectInteractionUpdate(context.Context, string, map[string]any) error {
	return interactionWriteForbidden()
}

func rejectInteractionDelete(context.Context, string) error {
	return interactionWriteForbidden()
}

func interactionWriteForbidden() error {
	return apperr.Forbidden("an interaction is recorded by logInteraction and cannot be edited")
}

// interactionResource is the permission that guards notes about an entity
// beyond the customer permission the functions already check: an employee's
// under employee, a supplier's under vendor.
func interactionResource(entityType string) string {
	switch strings.ToLower(strings.TrimSpace(entityType)) {
	case "employee":
		return "employee"
	case "supplier":
		return "vendor"
	}
	return ""
}

func (s *DefaultService) requireInteractionAccess(ctx context.Context, entityType, action string) error {
	resource := interactionResource(entityType)
	if resource == "" {
		return nil
	}
	if s.authz == nil {
		return apperr.Forbidden("notes about employees and suppliers need their permissions")
	}
	return s.authz.CheckPermission(ctx, resource, action)
}

// userDisplayName is the signed-in user's name for "logged by", when the
// user directory is available.
func (s *DefaultService) userDisplayName(ctx context.Context, userID string) string {
	if s.registry == nil || strings.TrimSpace(userID) == "" {
		return ""
	}
	svc, err := s.registry.Get(ctx, plugincaps.CapUserLookup)
	users, ok := svc.(plugincaps.UserLookupPort)
	if err != nil || !ok || users == nil {
		return ""
	}
	row, err := users.FindByID(ctx, userID)
	if err != nil || row == nil {
		return ""
	}
	for _, field := range []string{"full_name", "name", "display_name", "email"} {
		if v := strings.TrimSpace(conv.AsString(row[field])); v != "" {
			return v
		}
	}
	return ""
}


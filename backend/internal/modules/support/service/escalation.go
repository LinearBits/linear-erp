package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/assignmentnotice"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// tellEscalationRole tells the people of the role the company's own SLA rule
// names that a case was escalated, so that it reaches somebody even when it
// is assigned to nobody. Where none of them may work on the case, those who
// may see it are told, and everybody who works on it. The person who escalated
// it knows.
func (s *Service) tellEscalationRole(ctx context.Context, supportCase map[string]any) error {
	role, id := strings.TrimSpace(conv.AsString(storedSLA(supportCase)["escalation_role"])), conv.AsString(supportCase["id"])
	notes := crud.Get("Notification")
	if role == "" || id == "" || notes == nil || !underOwnRule(supportCase) {
		return nil
	}
	other := func(h plugincaps.PermissionHolder) bool { return !holdsRole(h, role) }
	workers, err := s.whoMay(ctx, plugincaps.ActionEdit, supportCase)
	if err != nil {
		return err
	}
	told := slices.DeleteFunc(slices.Clone(workers), other)
	if len(told) == 0 {
		readers, err := s.whoMay(ctx, plugincaps.ActionView, supportCase)
		if err != nil {
			return err
		}
		told = append(slices.DeleteFunc(readers, other), workers...)
	}
	name := strings.TrimSpace(conv.AsString(supportCase[supporttypes.NumberField]) + " " + conv.AsString(supportCase["subject"]))
	message := "It needs the role " + strings.ReplaceAll(role, "_", " ") + "."
	if strings.TrimSpace(conv.AsString(supportCase["assigned_to_id"])) == "" {
		message += " Nobody has it yet."
	}
	for _, h := range told {
		if h.UserID == tenant.FromContext(ctx).UserID {
			continue
		}
		if _, err := notes.Create(ctx, map[string]any{
			"auth_user_id": h.UserID,
			"type":         assignmentnotice.Type,
			"priority":     conv.AsString(supportCase["priority"]),
			"title":        "Case escalated: " + name,
			"message":      message,
			"entity_type":  supporttypes.EntitySupportCase,
			"entity_id":    id,
			"entity_name":  name,
			"action_url":   "/support/cases?record=" + url.QueryEscape(id),
			"metadata":     map[string]any{"record_id": id},
		}); err != nil {
			return fmt.Errorf("tell %s about support case %s: %w", h.UserID, id, err)
		}
	}
	return nil
}

// whoMay are the people who may do action on support cases and see this one.
func (s *Service) whoMay(ctx context.Context, action string, supportCase map[string]any) ([]plugincaps.PermissionHolder, error) {
	scope, authz := tenant.FromContext(ctx), pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	holders, err := plugincaps.PermissionHolders(ctx, authz, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "supportcase", Action: action,
	})
	if err != nil {
		return nil, fmt.Errorf("list who may %s a support case: %w", action, err)
	}
	return slices.DeleteFunc(holders, func(h plugincaps.PermissionHolder) bool {
		return !authz.PassesDataScope(h.Ctx, supporttypes.EntitySupportCase, supportCase)
	}), nil
}

// holdsRole reports whether role names one of the holder's roles or the
// built-in role it is based on. A rule may write "Store manager" for
// store_manager.
func holdsRole(h plugincaps.PermissionHolder, role string) bool {
	spelled := func(name string) string { return strings.ReplaceAll(lowered(name), " ", "_") }
	return slices.ContainsFunc(tenant.FromContext(h.Ctx).Grants(), func(g tenant.RoleGrant) bool {
		return g.RoleID == role || spelled(g.Role) == spelled(role) || spelled(g.BaseRoleType) == spelled(role)
	})
}

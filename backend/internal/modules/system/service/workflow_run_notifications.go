package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/notifycopy"

	"slices"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// A workflow run that fails in the background (an event, a schedule or a
// webhook started it) is otherwise seen only on the Runs page. Its owner, the
// person whose permissions it ran with, always hears about it through the
// bell, with a link to the run. When the owner is gone (no active role in the
// company any more) the company's administrators hear instead. A company may
// also tell its administrators or managers about every failed run (Settings >
// Workflow, failed_run_notify); each user's in-app and email choices apply.

const workflowRunFailedEvent events.Type = "workflow.run.failed"

const (
	workflowNotificationType        = "workflow"
	workflowRunNotificationMaxError = 300
)

// workflowRunEntityType is the record type of a workflow run, as its run
// events carry it (workflow.service_run_feed) and the entity registry names it.
const workflowRunEntityType = "WorkflowExecution"

// Translation keys of the failed-run alert (frontend
// components/context/translations/common.ts).
const (
	workflowFailedTitleKey   = "notifications.workflow.failed.title"
	workflowFailedMessageKey = "notifications.workflow.failed.message"
)

// RegisterWorkflowRunNotifications subscribes the failed-run alert.
func RegisterWorkflowRunNotifications(bus *events.Bus, deps pluginkit.ServiceDeps) {
	if bus == nil || deps.DB == nil {
		return
	}
	n := workflowRunNotifier{
		settings: func(ctx context.Context, companyID string) (workflowsettings.Settings, error) {
			return workflowsettings.Load(ctx, deps.CRUD, companyID)
		},
		recipients: func(ctx context.Context, roles []string) ([]string, error) {
			return approvalNotifier{deps: deps}.approverUsers(ctx, roles, nil)
		},
		owner: func(ctx context.Context, workflowID string) (string, error) {
			return workflowOwner(ctx, deps.Registry, workflowID)
		},
		active: func(ctx context.Context, userID string) bool {
			scope := tenant.FromContext(ctx)
			var found bool
			err := deps.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_roles ur JOIN workspace_members u ON u.id = ur.member_id
				WHERE ur.member_id = $1::uuid AND ur.tenant_id = $2::uuid
				  AND (ur.company_id = $3 OR ur.company_id IS NULL OR ur.company_id = '')
				  AND ur.is_active IS TRUE AND ur.deleted_at IS NULL
				  AND (ur.expires_at IS NULL OR ur.expires_at > now())
				  AND u.deleted_at IS NULL AND lower(coalesce(u.status, 'active')) = 'active')`,
				userID, scope.TenantID, scope.CompanyID).Scan(&found)
			return err == nil && found
		},
		notes: newNotificationService(deps),
		existingBatch: func(ctx context.Context, userIDs []string, key string) (map[string]bool, error) {
			scope := tenant.FromContext(ctx)
			return findExistingSourceEventRecipients(ctx, deps.DB, scope.TenantID, scope.CompanyID, userIDs, key)
		},
		exists: func(ctx context.Context, userID, key string) bool {
			scope := tenant.FromContext(ctx)
			var found bool
			err := deps.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications
				WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
				  AND auth_user_id = $3 AND metadata @> jsonb_build_object('source_event', $4::text))`,
				scope.TenantID, scope.CompanyID, userID, key).Scan(&found)
			return err == nil && found
		},
	}
	bus.Subscribe(workflowRunFailedEvent, "system.notify_failed_workflow_run", n.onFailed)
}

// workflowOwner asks workflow (workflow.owner) who owns the workflow of a
// failed run. A run fails only where workflow runs, so an unavailable
// workflow module has no owner to name: the company's administrators hear.
func workflowOwner(ctx context.Context, reg pluginkit.ServiceRegistry, workflowID string) (string, error) {
	workflows, ok, err := pluginkit.ResolveOptional(ctx, reg, pluginkit.WorkflowOwnerCapability)
	if err != nil {
		return "", fmt.Errorf("read workflow owner: %w", err)
	}
	if !ok {
		return "", nil
	}
	owner, err := workflows.WorkflowOwner(ctx, tenant.FromContext(ctx).TenantID, workflowID)
	if err != nil {
		return "", fmt.Errorf("read workflow owner: %w", err)
	}
	return owner, nil
}

type notificationCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

var _ notificationCreator = (*crud.CompositeService)(nil)

type workflowRunNotifier struct {
	settings   func(ctx context.Context, companyID string) (workflowsettings.Settings, error)
	recipients func(ctx context.Context, roles []string) ([]string, error)
	// owner is the workflow's owner ("" when the workflow is gone).
	owner func(ctx context.Context, workflowID string) (string, error)
	// active reports whether the user still holds an active role in the
	// run's company.
	active        func(ctx context.Context, userID string) bool
	notes         notificationCreator
	existingBatch func(ctx context.Context, userIDs []string, key string) (map[string]bool, error)
	exists        func(ctx context.Context, userID, key string) bool
}

// failedRunRoles are the approver roles a company's setting adds to a
// failed-run alert; nil is nobody beyond the owner.
func failedRunRoles(notify string) []string {
	switch notify {
	case workflowsettings.NotifyAdmins:
		return []string{approvalchain.RoleCompanyAdmin}
	case workflowsettings.NotifyManagers:
		return []string{"manager"}
	}
	return nil
}

// failedRunRecipients is who hears about a failed run: the workflow owner
// while they can still act in the company, the company's administrators when
// the owner is gone (nobody else would hear), plus whoever the company's
// setting adds. Each user once.
func (n workflowRunNotifier) failedRunRecipients(ctx context.Context, workflowID string, settings workflowsettings.Settings) ([]string, error) {
	roles := failedRunRoles(settings.FailedRunNotify)
	var recipients []string
	owner, err := n.owner(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if owner != "" && n.active(ctx, owner) {
		recipients = append(recipients, owner)
	} else if !slices.Contains(roles, approvalchain.RoleCompanyAdmin) {
		roles = append(roles, approvalchain.RoleCompanyAdmin)
	}
	if len(roles) == 0 {
		return recipients, nil
	}
	fromRoles, err := n.recipients(ctx, roles)
	if err != nil {
		return nil, err
	}
	for _, userID := range fromRoles {
		if !slices.Contains(recipients, userID) {
			recipients = append(recipients, userID)
		}
	}
	return recipients, nil
}

func (n workflowRunNotifier) onFailed(ctx context.Context, e events.Event) error {
	if e.TenantID == "" || e.CompanyID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: e.TenantID, CompanyID: e.CompanyID})
	settings, err := n.settings(ctx, e.CompanyID)
	if err != nil {
		return fmt.Errorf("read workflow settings: %w", err)
	}
	recipients, err := n.failedRunRecipients(ctx, strings.TrimSpace(conv.AsString(e.Payload["workflow_id"])), settings)
	if err != nil {
		return err
	}
	if len(recipients) == 0 {
		return nil
	}
	executionID := strings.TrimSpace(conv.AsString(e.Payload["execution_id"]))
	if executionID == "" {
		executionID = e.EntityID
	}
	name := strings.TrimSpace(conv.AsString(e.Payload["workflow_name"]))
	if name == "" {
		name = "A workflow"
	}
	message := strings.TrimSpace(conv.AsString(e.Payload["error"]))
	if message == "" {
		message = "The run stopped with an error."
	}
	if runes := []rune(message); len(runes) > workflowRunNotificationMaxError {
		message = string(runes[:workflowRunNotificationMaxError]) + "…"
	}
	// The hint follows the error as a sentence of its own.
	if !strings.ContainsRune(".!?…。؟", []rune(message)[len([]rune(message))-1]) {
		message += "."
	}
	// The reader's language is the client's: it renders the text from these
	// keys and params (notifycopy); the English below is the fallback.
	copyParams := map[string]any{"workflow": name, "error": message}
	message += " Open the run to see which step failed and retry it once the cause is fixed."
	key := e.DedupKey
	if key == "" {
		key = string(workflowRunFailedEvent) + ":" + executionID
	}
	var alreadyNotified map[string]bool
	if n.existingBatch != nil {
		if alreadyNotified, err = n.existingBatch(ctx, recipients, key); err != nil {
			return err
		}
	}
	for _, userID := range recipients {
		// An event is delivered at least once: a retry finds the row it wrote.
		if alreadyNotified != nil {
			if alreadyNotified[userID] {
				continue
			}
		} else if n.exists != nil && n.exists(ctx, userID, key) {
			continue
		}
		if _, err := n.notes.Create(ctx, map[string]any{
			"auth_user_id": userID,
			"type":         workflowNotificationType,
			"priority":     "high",
			"title":        name + " failed",
			"message":      message,
			// The record type run events and the runs list use for a run.
			"entity_type": workflowRunEntityType,
			"entity_id":   executionID,
			"action_url":  "/workflow/executions/" + executionID,
			"metadata": notifycopy.Metadata(map[string]any{"source_event": key, "execution_id": executionID},
				workflowFailedTitleKey, workflowFailedMessageKey, copyParams),
		}); err != nil {
			return fmt.Errorf("notify %s of failed run %s: %w", userID, executionID, err)
		}
	}
	return nil
}

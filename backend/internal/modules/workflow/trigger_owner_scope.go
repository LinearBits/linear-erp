package workflow

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ownerSeesEventRecord applies the owner's row-level data scope and field
// rules to an event's record, as the ERP applies them when the owner reads the
// record. Holding a record type's view permission is not seeing every record
// of it: an employee sees their own expenses, a cashier their own till
// sessions. The event of a record outside the owner's scope is refused (the
// returned reason), and fields the owner may not read leave the payload.
func (s *Service) ownerSeesEventRecord(ctx context.Context, ownerID, entityType, entityID string, trigger *nodes.ERPTriggerData) string {
	if ownerID == "" || !hasViewPermission(entityType) {
		return ""
	}
	authz := authorizationPort()
	scope := tenant.FromContext(ctx)
	ownerCtx, err := plugincaps.ContextForUser(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: ownerID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil {
		// ownerMayViewRecords has said so; the run meets the ERP's own gates,
		// which refuse an owner who is gone.
		return ""
	}
	if trigger.Payload != nil {
		trigger.Payload = authz.StripReadRestrictedFields(ownerCtx, entityType, trigger.Payload)
	}
	// A row with no fields passes only a scope that admits every record.
	if authz.PassesDataScope(ownerCtx, entityType, map[string]any{}) {
		return ""
	}
	access := s.ownerRecordAccess()
	if access == nil || entityID == "" {
		return ownerOutOfScopeReason(entityType)
	}
	if _, err := access.Get(ownerCtx, entityType, entityID); err != nil {
		if !apperr.IsForbidden(err) && !apperr.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "workflow.trigger.owner_scope_check_failed",
				logging.ErrorAttr(err),
				slog.String("owner_id", ownerID),
				slog.String("entity_type", entityType),
				slog.String(logging.FieldFailureLocation, "workflow.ownerSeesEventRecord"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
		}
		return ownerOutOfScopeReason(entityType)
	}
	return ""
}

// ownerRecordAccess is the ERP access runs read records through; nil without
// a CRUD port.
func (s *Service) ownerRecordAccess() *entityaccess.Service {
	if s.exec == nil {
		return nil
	}
	env, _ := s.exec.Env().(nodes.Env)
	if erp, ok := env.CRUD.(*erpAdapter); ok && erp != nil {
		return erp.access
	}
	return nil
}

func ownerOutOfScopeReason(entityType string) string {
	return fmt.Sprintf("Skipped: this %s record is not one the owner of this workflow may see (they see only some %s records), so the event was not handed to it. Have someone who sees every such record own the workflow.", entityType, entityType)
}

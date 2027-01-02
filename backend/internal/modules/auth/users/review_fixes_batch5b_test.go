package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type recordedAuditWrite struct {
	scope  tenant.Scope
	entity string
	action string
}

type spyAuditWriter struct {
	audit.NullWriter
	entries []recordedAuditWrite
}

func (s *spyAuditWriter) Write(ctx context.Context, entityType, _, action string, _ map[string]any) {
	s.entries = append(s.entries, recordedAuditWrite{
		scope:  tenant.FromContext(ctx),
		entity: entityType,
		action: action,
	})
}

func TestUserCreateAndDeleteAuditStampsTargetTenantForPlatformOperator(t *testing.T) {
	spy := &spyAuditWriter{}
	outbox := &recordingOutbox{}
	svc := newTestService(t, Deps{Outbox: outbox, Audit: spy})
	user := &types.User{
		ID:               "u-target",
		TenantID:         "tenant-target",
		DefaultCompanyID: "co-target",
		Email:            "person@target.example",
		Status:           "active",
	}

	operatorCtx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op-1", Role: "platform_admin"})
	if err := svc.publishUserCreated(operatorCtx, user, "cashier"); err != nil {
		t.Fatalf("publishUserCreated: %v", err)
	}
	if len(spy.entries) != 1 || spy.entries[0].action != "user_created" || spy.entries[0].scope.TenantID != "tenant-target" {
		t.Fatalf("create audit entries = %+v, want tenant-target", spy.entries)
	}

	shop := newTillShop(t)
	deleteSpy := &spyAuditWriter{}
	shop.svc.audit = deleteSpy
	shop.svc.userRepo = employeeAccounts{shop.users}
	shop.svc.hrAccounts = nil
	deleteOperatorCtx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op-1", Role: "platform_admin"})
	if err := shop.svc.DeleteUser(deleteOperatorCtx, "karim"); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	var deletedAudit *recordedAuditWrite
	for i := range deleteSpy.entries {
		if deleteSpy.entries[i].action == "user.deleted" {
			deletedAudit = &deleteSpy.entries[i]
		}
	}
	if deletedAudit == nil || deletedAudit.scope.TenantID != "t1" {
		t.Fatalf("delete audit entries = %+v, want user.deleted with TenantID t1", deleteSpy.entries)
	}
}

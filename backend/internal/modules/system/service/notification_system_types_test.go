package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A type that emails without the recipient opting in (a payslip) is written
// by the system; a signed-in user cannot send one to a colleague.
func TestNotificationEmailByDefaultTypesAreSystemOnly(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	notes := newNotificationService(deps)
	note := func() map[string]any {
		return map[string]any{"title": "Your payslip", "message": "Open this link", "type": " Payslip ", "auth_user_id": "u2"}
	}

	user := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1"})
	if _, err := notes.Create(user, note()); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("a user sent a payslip notification: err=%v", err)
	}
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := notes.Create(system, note()); err != nil {
		t.Fatalf("the payslip subscriber could not notify: %v", err)
	}
	if _, err := notes.Create(user, map[string]any{"title": "Mention", "message": "hi", "type": "mention", "auth_user_id": "u2"}); err != nil {
		t.Fatalf("an ordinary notification was refused: %v", err)
	}
}

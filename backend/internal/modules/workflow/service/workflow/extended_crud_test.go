package workflowsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func extendedCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
}

func TestExtended_CreateResourcesRejectMissingRequiredValues(t *testing.T) {
	svc, _ := newExtendedTestService(t)
	ctx := extendedCtx()
	tests := []struct {
		name string
		call func() error
	}{
		{"secret", func() error { _, err := svc.CreateSecret(ctx, "", ""); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			var appErr *apperr.AppError
			ok := errors.As(err, &appErr)
			if !ok || appErr.Code != apperr.CodeValidation {
				t.Fatalf("expected a validation error, got %T %v", err, err)
			}
		})
	}
}

func TestExtended_ListSecrets_Empty(t *testing.T) {
	svc, _ := newExtendedTestService(t)
	got, err := svc.ListSecrets(extendedCtx())
	if err != nil || len(got) != 0 {
		t.Fatalf("ListSecrets: got=%v err=%v", got, err)
	}
}

func TestExtended_CreateAndGetSecret(t *testing.T) {
	svc, _ := newExtendedTestService(t)
	ctx := extendedCtx()
	sec, err := svc.CreateSecret(ctx, "webhook_secret", "hmac-key")
	if err != nil || sec.Name != "webhook_secret" {
		t.Fatalf("CreateSecret: sec=%+v err=%v", sec, err)
	}
	got, err := svc.GetSecret(ctx, sec.ID)
	if err != nil || got.Name != "webhook_secret" {
		t.Fatalf("GetSecret: %+v err=%v", got, err)
	}
}

func TestExtended_UpdateAndDeleteSecret(t *testing.T) {
	svc, _ := newExtendedTestService(t)
	ctx := extendedCtx()
	sec, err := svc.CreateSecret(ctx, "api", "tok")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.UpdateSecret(ctx, sec.ID, "api-renamed", "tok2")
	if err != nil || updated.Name != "api-renamed" {
		t.Fatalf("UpdateSecret: %+v err=%v", updated, err)
	}
	if err := svc.DeleteSecret(ctx, sec.ID); err != nil {
		t.Fatal(err)
	}
}

func TestExtended_WorkflowIDValidation(t *testing.T) {
	svc, repo := newExtendedTestService(t)
	ctx := extendedCtx()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Name: "Flow"}

	checkErr := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "workflow id is required") {
			t.Fatalf("expected workflow id validation error, got %v", err)
		}
	}

	_, err := svc.GetEndpointTrigger(ctx, "")
	checkErr(err)
}

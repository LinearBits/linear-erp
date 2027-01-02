package service

import (
	"context"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestGetWorkspaceUsageRequiresTenant(t *testing.T) {
	svc := &DefaultService{}
	_, err := svc.GetWorkspaceUsage(context.Background(), struct{}{})
	if apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("expected 401 when tenant context is missing, got %v (status %d)", err, apperr.HTTPStatus(err))
	}
	_, err = svc.GetWorkspaceUsage(tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "tenant_admin"}), struct{}{})
	if apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("expected 401 when TenantID is empty, got %v (status %d)", err, apperr.HTTPStatus(err))
	}
}

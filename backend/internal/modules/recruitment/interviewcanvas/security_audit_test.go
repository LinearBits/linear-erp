package interviewcanvas

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type allowEditAuthz struct{ plugincaps.AuthorizationPort }

func (allowEditAuthz) CheckPermission(context.Context, string, string) error { return nil }

func TestAuthorizeInterviewerChecksCompanyAccess(t *testing.T) {
	h := &Handler{authz: allowEditAuthz{}}
	h.WithSecurityDeps(nil, func(_ context.Context, userID, companyID, tenantID string) (bool, error) {
		return userID == "u-ok" && companyID == "c1" && tenantID == "t1", nil
	})

	caller := &claims.Claims{UserID: "u-revoked", TenantID: "t1", CompanyID: "c1", Role: "hr"}
	if _, err := h.authorizeInterviewer(context.Background(), caller, "t1", "c1"); !apperr.IsForbidden(err) {
		t.Fatalf("revoked member: got %v, want forbidden", err)
	}

	okCaller := &claims.Claims{UserID: "u-ok", TenantID: "t1", CompanyID: "c1", Role: "hr"}
	if _, err := h.authorizeInterviewer(context.Background(), okCaller, "t1", "c1"); err != nil {
		t.Fatalf("allowed member: unexpected err %v", err)
	}
}

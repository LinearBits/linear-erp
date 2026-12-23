package entityplugin

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Reviewers names the right somebody needs to decide a kind of record, and who
// can tell who holds it.
type Reviewers struct {
	Authz    plugincaps.AuthorizationPort
	Resource string
	Action   string
}

// SoleReviewer reports whether the caller administers the company and nobody
// else in it could decide the record: waiting for a second person would then be
// waiting for ever. A company that wants its administrators never to decide
// their own records turns that off in the workflow settings.
func SoleReviewer(ctx context.Context, r Reviewers) (bool, error) {
	scope := tenant.FromContext(ctx)
	if r.Authz == nil || strings.TrimSpace(scope.UserID) == "" ||
		!scope.HasRole(approvalchain.IsAdminRole) || !workflowsettings.Current(ctx).AllowAdminSelfApproval {
		return false, nil
	}
	others, err := plugincaps.CountCompanyApprovers(ctx, r.Authz, plugincaps.AuthorizeRequest{
		UserID: scope.UserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Resource: r.Resource, Action: r.Action,
	}, 1)
	if errors.Is(err, plugincaps.ErrApproverCountUnavailable) {
		return false, nil
	}
	return err == nil && others == 0, err
}

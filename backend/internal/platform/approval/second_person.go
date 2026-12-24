package approval

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var ErrSelfApproval = errors.New("approval requires a different user")

func ConsumeSecondPerson(ctx context.Context, token, tenantID, companyID string, want Binding, now time.Time) (Claims, error) {
	claims, err := Consume(ctx, token, tenantID, companyID, want, now)
	if err != nil {
		return Claims{}, err
	}
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	approver := strings.TrimSpace(claims.ApproverUserID)
	authority := strings.TrimSpace(claims.AuthorityUserID())
	if approver == "" || approver == caller || authority == caller {
		return Claims{}, ErrSelfApproval
	}
	return claims, nil
}

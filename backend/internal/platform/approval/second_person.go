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
	approver := strings.TrimSpace(claims.ApproverUserID)
	if approver == "" || approver == strings.TrimSpace(tenant.FromContext(ctx).UserID) {
		return Claims{}, ErrSelfApproval
	}
	return claims, nil
}

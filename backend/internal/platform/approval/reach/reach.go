// Package reach answers, at the moment a person approves a till step, whether
// their own limit covers it. The step itself decides again when it spends the
// approval; without this the till said "approved", the cashier took the money,
// and only then was the approval refused.
package reach

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// slack absorbs float noise when a figure meets a limit exactly.
const slack = 1e-6

// Step is what is being approved. DiscountPercent is the till's word for how
// deep the discount cuts; checkout works out its own.
type Step struct {
	Action          string
	Amount          *float64
	DiscountPercent *float64
}

// Approver is the person approving, in the company of the till. Self is true
// when they read the answer themselves, on their own device; at the till the
// cashier reads it with them.
type Approver struct {
	UserID, TenantID, CompanyID string
	Self                        bool
}

func (a Approver) whose() string {
	if a.Self {
		return "your"
	}
	return "this approver's"
}

func (a Approver) next(whom string) string {
	if a.Self {
		return "leave it for " + whom
	}
	return "ask " + whom
}

// Problem says why the approver cannot approve step, or "" when nothing here
// stands in the way. An error means the limits could not be read.
func Problem(ctx context.Context, auth plugincaps.AuthorizationPort, settings possettings.Lister, who Approver, step Step) (string, error) {
	action := strings.ToLower(strings.TrimSpace(step.Action))
	request := plugincaps.AuthorizeRequest{
		UserID: who.UserID, TenantID: who.TenantID, CompanyID: who.CompanyID, Action: plugincaps.ActionCreate,
	}
	switch action {
	case approval.ActionApplyDiscount:
		if step.DiscountPercent == nil {
			return "", nil
		}
		request.Resource = "sale"
	case approval.ActionProcessReturn, approval.ActionCashRefund, approval.ActionRefundDeposit:
		request.Resource = "return"
	default:
		return "", nil
	}
	limits, err := plugincaps.RoleLimitsForUser(ctx, auth, request)
	if apperr.HTTPStatus(err) == http.StatusForbidden {
		return fmt.Sprintf("%s role does not cover this step; %s", who.whose(), who.next("a manager")), nil
	}
	if errors.Is(err, plugincaps.ErrUserRoleLimitsUnavailable) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if action != approval.ActionApplyDiscount {
		return refundProblem(who, limits, action, step.Amount), nil
	}
	rules, err := possettings.Read(ctx, settings, who.TenantID, who.CompanyID)
	if err != nil {
		return "", err
	}
	return discountProblem(who, limits.DiscountCap(rules.DiscountCap), *step.DiscountPercent), nil
}

func discountProblem(who Approver, limit, percent float64) string {
	if percent <= limit+slack {
		return ""
	}
	return fmt.Sprintf("%s limit is %s%% and the discount is %s%%; %s",
		who.whose(), figure(limit), figure(percent), who.next("somebody with a higher limit"))
}

func refundProblem(who Approver, limits plugincaps.RoleLimits, action string, amount *float64) string {
	if !limits.CanRefund {
		return fmt.Sprintf("%s role does not allow refunds; %s", who.whose(), who.next("a manager"))
	}
	if action != approval.ActionCashRefund && amount != nil && limits.MaxRefundAmount > 0 && *amount > limits.MaxRefundAmount+slack {
		return fmt.Sprintf("%s limit is %s and the refund is %s; %s",
			who.whose(), money.ExactText(limits.MaxRefundAmount), money.ExactText(*amount), who.next("somebody with a higher limit"))
	}
	return ""
}

// figure writes a percentage to at most two decimals: 50, 12.5.
func figure(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

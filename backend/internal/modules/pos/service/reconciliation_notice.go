package service

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// SessionTotalChangedNotification is the type of the notice about a closed
	// session whose sales and cash movements no longer give what it was closed on.
	SessionTotalChangedNotification = "till_total_changed"
	// maxTotalChangedReaders bounds how many people one notice goes to.
	maxTotalChangedReaders = 25
)

// TellBy lets the job tell the people who approve at the till what it finds.
func (j *ReconciliationJob) TellBy(authz plugincaps.AuthorizationPort, txs db.TxManager) *ReconciliationJob {
	j.authz, j.txs = authz, txs
	return j
}

// tellDrift tells them about one session, once however often it is checked.
func (j *ReconciliationJob) tellDrift(ctx context.Context, sess map[string]any, stored, now float64) error {
	notes := crud.Get("Notification")
	if notes == nil || j.authz == nil || j.txs == nil {
		return nil
	}
	scope, id := tenant.FromContext(ctx), conv.AsString(sess["id"])
	told, _, err := j.repo.List(ctx, "Notification", pagination.SkipTotal(map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "type": SessionTotalChangedNotification, "entity_id": id,
	}), 1, 0)
	if err != nil || len(told) > 0 {
		return err
	}
	company, err := j.repo.Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return err
	}
	holders, err := plugincaps.PermissionHolders(ctx, j.authz, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "pos", Action: plugincaps.ActionApprove,
	})
	if err != nil {
		return fmt.Errorf("list who approves at the till: %w", err)
	}
	currency := strings.ToUpper(strings.TrimSpace(conv.AsString(company["currency"])))
	amount := func(v float64) string {
		return strings.TrimSpace(strconv.FormatFloat(v, 'f', money.Decimals(currency), 64) + " " + currency)
	}
	name := strings.TrimSpace("Till session " + conv.AsString(sess["session_number"]))
	message := fmt.Sprintf("It was closed with %s expected in the drawer. Its sales and cash movements now come to %s. "+
		"Something was added or changed after the close. Open the session to check it.", amount(stored), amount(now))
	return j.txs.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		left := maxTotalChangedReaders
		for _, h := range holders {
			if left == 0 {
				break
			}
			if !j.authz.PassesDataScope(h.Ctx, "CashierSession", sess) {
				continue
			}
			left--
			if _, err := notes.Create(ctx, map[string]any{
				"auth_user_id": h.UserID, "type": SessionTotalChangedNotification, "priority": "high",
				"title": name + " no longer adds up", "message": message,
				"entity_type": "CashierSession", "entity_id": id, "action_url": "/pos/sessions?record=" + url.QueryEscape(id),
			}); err != nil {
				return fmt.Errorf("tell %s about session %s: %w", h.UserID, id, err)
			}
		}
		return nil
	})
}

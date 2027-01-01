package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// billingProblemField is where a subscription's raw_payload keeps why it
	// was not billed when it was due.
	billingProblemField = "billing_problem"

	// notBilledNotification is the type of the notice about it. People switch it
	// with the one about their other invoices that repeat and were not made.
	notBilledNotification = "recurring_invoice"
)

// WithActions sets how the job asks the company's rules on what people do to a
// subscription, before it does the same by itself. Without it none is asked.
func (j *RenewalJob) WithActions(ask func(ctx context.Context, action string, payload any) error) *RenewalJob {
	j.askAction = ask
	return j
}

// mayMove asks the company's rule on the action people use for what the night
// is about to do: a pause, the end of one, or a cancellation.
func (j *RenewalJob) mayMove(ctx context.Context, id, from, to, reason string) error {
	action, call := "", map[string]any{"id": id}
	switch {
	case from == to || j.askAction == nil:
		return nil
	case to == subscriptionStatusPaused:
		action = "pauseSubscription"
	case to == subscriptionStatusCancelled:
		action, call["reason"] = "cancelSubscription", reason
	case from == subscriptionStatusPaused:
		action = "resumeSubscription"
	default:
		return nil
	}
	return j.askAction(ctx, action, call)
}

// notBilledError is why a subscription that was due was left as it was.
type notBilledError struct{ error }

func (e notBilledError) Unwrap() error { return e.error }

// notRenewed says why a subscription was left as it was: in the log, and on
// itself when it was due and its company can put it right. It reports whether
// that was a refusal; anything else fails the run, which is then repeated.
func (j *RenewalJob) notRenewed(ctx context.Context, ref subscriptionRef, err error, untold notBilled) (refused bool) {
	refused = apperr.IsClientStatus(err)
	if problem := companyProblem(err); problem != "" {
		if keepErr := j.keepBillingProblem(ctx, ref, problem, untold); keepErr != nil {
			err, refused = errors.Join(err, keepErr), false
		}
	}
	level, event := slog.LevelError, "subscriptions.renewal.subscription_failed"
	if refused {
		level, event = slog.LevelWarn, "subscriptions.renewal.subscription_refused"
	}
	logging.InfraEvent(ctx, level, event,
		logging.ErrorAttr(err),
		slog.String("tenant_id", ref.TenantID),
		slog.String("company_id", ref.CompanyID),
		slog.String("subscription_id", ref.ID),
	)
	return refused
}

// companyProblem is why a subscription was not billed when its company can put
// it right: finance or a rule of its own refused it, or that rule is broken. It
// is blank for a failure of the server, and when nothing was due.
func companyProblem(err error) string {
	var due notBilledError
	var refusal *apperr.AppError
	if !errors.As(err, &due) || !errors.As(err, &refusal) {
		return ""
	}
	details, _ := refusal.Details.(map[string]any)
	if !apperr.IsClientStatus(err) && details[rulehooks.RefusedBy] == nil {
		return ""
	}
	problem := strings.TrimSpace(refusal.Message)
	first, size := utf8.DecodeRuneInString(problem)
	problem = string(unicode.ToUpper(first)) + problem[size:]
	if last, _ := utf8.DecodeLastRuneInString(problem); !unicode.IsPunct(last) {
		problem += "."
	}
	return problem
}

const keepBillingProblemSQL = `
WITH was AS (
	SELECT s.id, to_jsonb(s) AS record FROM customer_subscriptions s
	WHERE s.id = $1 AND s.tenant_id = $2::uuid AND s.company_id = $3
	  AND s.raw_payload ->> '` + billingProblemField + `' IS DISTINCT FROM $4
	FOR UPDATE)
UPDATE customer_subscriptions s
SET raw_payload = COALESCE(s.raw_payload, '{}'::jsonb) || jsonb_build_object('` + billingProblemField + `', $4::text), updated_at = NOW()
FROM was WHERE s.id = was.id
RETURNING was.record, to_jsonb(s)`

// keepBillingProblem says on the subscription why it was not billed. Whoever
// set it up is told once, until it is billed again.
func (j *RenewalJob) keepBillingProblem(ctx context.Context, ref subscriptionRef, problem string, untold notBilled) error {
	scope := tenant.Scope{TenantID: ref.TenantID, CompanyID: ref.CompanyID}
	var before, after map[string]any
	err := j.txMgr.WithTx(tenant.WithScope(ctx, scope), func(ctx context.Context, _ db.Tx) error {
		before, after = nil, nil
		err := db.TxFromContext(ctx).QueryRow(ctx, keepBillingProblemSQL, ref.ID, ref.TenantID, ref.CompanyID, problem).Scan(&before, &after)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return crud.PublishUpdated(ctx, subscriptionstypes.EntityCustomerSubscription, ref.ID, before, after)
	})
	if err != nil || before == nil {
		return err
	}
	stored, _ := conv.JSONObject(before["raw_payload"])
	if stored[billingProblemField] == nil {
		untold.add(scope, before, problem)
	}
	return nil
}

// withoutBillingProblem takes the problem off a subscription that is renewed
// again, beside what else changes of its raw_payload.
func withoutBillingProblem(rawPayload, patch map[string]any) map[string]any {
	if rawPayload[billingProblemField] == nil {
		return patch
	}
	if patch == nil {
		patch = map[string]any{}
	}
	patch[billingProblemField] = nil
	return patch
}

// notBilled are the subscriptions of a run that whoever set them up does not
// know of yet: one notice for all of theirs.
type notBilled map[noticeReader]*notBilledNotice

type noticeReader struct {
	scope  tenant.Scope
	userID string
}

type notBilledNotice struct {
	subscriptions int
	// The first one.
	id, name, problem string
}

func (n notBilled) add(scope tenant.Scope, row map[string]any, problem string) {
	reader := noticeReader{scope: scope, userID: strings.TrimSpace(conv.AsString(row["created_by_id"]))}
	if reader.userID == "" {
		return
	}
	if n[reader] == nil {
		sub := lockedSubscription{
			PlanName: conv.AsString(row["plan_name"]), Name: conv.AsString(row["name"]), SubscriptionNumber: conv.AsString(row["subscription_number"]),
		}
		n[reader] = &notBilledNotice{id: conv.AsString(row["id"]), name: sub.label(), problem: problem}
	}
	n[reader].subscriptions++
}

// tell sends the notices. The subscription says it all the same, so one that
// cannot be sent does not fail the run.
func (n notBilled) tell(ctx context.Context) {
	notes := crud.Get("Notification")
	if notes == nil {
		return
	}
	for reader, notice := range n {
		title, message := notice.name+" was not billed", notice.problem+" It is tried again every night."
		link := "/subscriptions/customers?record=" + url.QueryEscape(notice.id)
		if notice.subscriptions > 1 {
			title = fmt.Sprintf("%d subscriptions were not billed", notice.subscriptions)
			message, link = "The overview of your subscriptions says why. They are tried again every night.", "/subscriptions"
		}
		if _, err := notes.Create(tenant.WithScope(ctx, reader.scope), map[string]any{
			"auth_user_id": reader.userID, "type": notBilledNotification, "priority": "normal",
			"title": title, "message": message, "action_url": link,
		}); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "subscriptions.renewal.notice_failed", logging.ErrorAttr(err),
				slog.String("tenant_id", reader.scope.TenantID), slog.String("company_id", reader.scope.CompanyID))
		}
	}
}

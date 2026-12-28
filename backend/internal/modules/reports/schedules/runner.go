package schedules

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	pluginID = "reports"
	// lease is how long a worker may take over one run before another takes it.
	lease = 10 * time.Minute
	// runTimeout ends a run well inside its lease.
	runTimeout = 3 * time.Minute
	batchSize  = 100
)

// retryAfter are the waits before a run that failed for a passing reason is
// tried again; after the last one it is recorded as failed.
var retryAfter = []time.Duration{5 * time.Minute, 20 * time.Minute}

const (
	reasonNoEmail = "Email is not set up on this server, so nothing can be sent."
	reasonBroken  = "The report could not be made. It is tried again at its next time."
)

// errClaimLost stops a run another worker took over, or whose schedule was
// deleted meanwhile.
var errClaimLost = errors.New("schedules: the claim ran out")

type due struct{ tenantID, companyID, id string }

// RunDue sends every schedule that is due and returns how many it handled. The
// rows belong to every tenant, so finding them reads past row-level security;
// each one is then claimed and run in its own tenant and company. A company
// that is closed or suspended keeps its schedules waiting.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	now := s.deps.Now(ctx)
	rows, err := s.deps.DB.Query(tenant.BypassContext(ctx), `SELECT r.tenant_id::text, r.company_id, r.id FROM report_schedules r
		JOIN tenants t ON t.id = r.tenant_id AND t.deleted_at IS NULL AND t.is_active
		JOIN companies c ON c.id = r.company_id AND c.tenant_id = r.tenant_id AND c.deleted_at IS NULL AND c.is_active
		WHERE r.is_active AND r.next_run_at <= $1 AND (r.claimed_until IS NULL OR r.claimed_until <= $1)
		ORDER BY r.next_run_at LIMIT $2`, now, batchSize)
	if err != nil {
		return 0, fmt.Errorf("schedules: find what is due: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		return d, row.Scan(&d.tenantID, &d.companyID, &d.id)
	})
	if err != nil {
		return 0, fmt.Errorf("schedules: find what is due: %w", err)
	}
	handled := 0
	for _, d := range found {
		if ctx.Err() != nil {
			break
		}
		ran, err := s.run(tenant.WithScope(ctx, tenant.Scope{TenantID: d.tenantID, CompanyID: d.companyID, UserID: "system", Role: "system"}), d.id)
		if err != nil {
			logging.LogInfraFailure(ctx, "reports.schedule_failed", "schedules.RunDue", "run", err)
		}
		if ran {
			handled++
		}
	}
	//nolint:nilerr // intentional fallback/not-found return
	return handled, nil
}

// run claims one due schedule, makes its report and settles it. The report
// covers the days of the latest time it was due: after an outage one report
// goes, not one for every time that was missed.
func (s *Service) run(ctx context.Context, id string) (bool, error) {
	now := s.deps.Now(ctx).Truncate(time.Microsecond)
	claim := now.Add(lease)
	v, ok, err := s.claim(ctx, id, now, claim)
	if err != nil || !ok {
		return false, err
	}
	if !s.deps.IsPluginEnabled(ctx, tenant.FromContext(ctx).TenantID, pluginID) {
		return false, s.release(ctx, id, claim, now.Add(time.Hour), false)
	}
	at := v.latest(now)
	if v.nextRunAt != nil && at.Before(*v.nextRunAt) {
		at = *v.nextRunAt
	}
	o := outcome{key: "due:" + at.UTC().Format(time.RFC3339), due: at}
	if !s.deps.Mail.Available() {
		o.reason = reasonNoEmail
	} else if o.report, err = s.makeAsOwner(ctx, v, at); err != nil {
		var final bool
		if o.reason, final = s.reason(ctx, v, err); !final {
			logging.L(ctx).Warn("reports.schedule_attempt_failed", slog.String("schedule_id", id), slog.Int("attempt", v.attempts), logging.ErrorAttr(err))
			if v.attempts <= len(retryAfter) {
				return false, s.release(ctx, id, claim, now.Add(retryAfter[v.attempts-1]), true)
			}
		}
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		if err := s.settle(ctx, id, claim, now, v.next(now)); err != nil {
			return err
		}
		return s.record(ctx, v, o)
	})
	if errors.Is(err, errClaimLost) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) claim(ctx context.Context, id string, now, until time.Time) (stored, bool, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `UPDATE report_schedules SET claimed_until = $5, attempts = attempts + 1
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND is_active AND next_run_at <= $4
			AND (claimed_until IS NULL OR claimed_until <= $4)
		RETURNING `+scheduleColumns, scope.TenantID, scope.CompanyID, id, now, until)
	if err != nil {
		return stored{}, false, fmt.Errorf("schedules: claim a schedule: %w", err)
	}
	v, err := pgx.CollectExactlyOneRow(rows, scanSchedule)
	if errors.Is(err, pgx.ErrNoRows) {
		return stored{}, false, nil
	}
	if err != nil {
		return stored{}, false, fmt.Errorf("schedules: claim a schedule: %w", err)
	}
	return v, true, nil
}

// release gives a claim back, to be taken again at from.
func (s *Service) release(ctx context.Context, id string, claim, from time.Time, tried bool) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE report_schedules
		SET claimed_until = $4, attempts = CASE WHEN $5 THEN attempts ELSE 0 END
		WHERE tenant_id = $1 AND id = $2 AND claimed_until = $3`, scope.TenantID, id, claim, from, tried); err != nil {
		return fmt.Errorf("schedules: release a schedule: %w", err)
	}
	return nil
}

// settle ends a claim and sets the next time, unless somebody gave the
// schedule another one while it ran.
func (s *Service) settle(ctx context.Context, id string, claim, now, next time.Time) error {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE report_schedules SET claimed_until = NULL, attempts = 0,
			next_run_at = CASE WHEN next_run_at <= $4 THEN $5 ELSE next_run_at END
		WHERE tenant_id = $1 AND id = $2 AND claimed_until = $3`, scope.TenantID, id, claim, now, next)
	if err != nil {
		return fmt.Errorf("schedules: settle a schedule: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errClaimLost
	}
	return nil
}

// errOwnerGone refuses a run whose owner no longer works in the company.
var errOwnerGone = apperr.Forbidden("the owner of this schedule has no role in this company")

// makeAsOwner makes the report with the roles its owner holds now.
func (s *Service) makeAsOwner(ctx context.Context, v stored, at time.Time) (*made, error) {
	scope := tenant.FromContext(ctx)
	ownerCtx, err := plugincaps.ContextForUser(ctx, s.authz, plugincaps.AuthorizeRequest{
		UserID: v.runsAs, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil {
		if apperr.IsForbidden(err) {
			return nil, errOwnerGone
		}
		return nil, err
	}
	ownerCtx, cancel := context.WithTimeout(ownerCtx, runTimeout)
	defer cancel()
	return s.make(ownerCtx, v.Schedule, at)
}

// reason says why a report was not made. final is false for a failure that may
// pass, which is worth another try.
func (s *Service) reason(ctx context.Context, v stored, err error) (reason string, final bool) {
	if !apperr.IsClientStatus(err) {
		return reasonBroken, false
	}
	if apperr.ToErrorCode(err) == apperr.ErrCodePluginNotEnabled {
		return "The app this report comes from is switched off.", true
	}
	if apperr.IsForbidden(err) {
		who := "The person who set this up"
		if names, err := s.names(ctx, []stored{v}); err == nil && names[v.runsAs] != "" {
			who = names[v.runsAs]
		}
		return who + " may no longer read this report, so nothing was sent. Somebody who may read it can open the schedule and save it.", true
	}
	return apperr.ClientMessage(err), true
}

// queue puts the report in the outbox, one email for each recipient so nobody
// sees who else gets it.
func (s *Service) queue(ctx context.Context, v stored, runID string, o outcome) error {
	mail := o.report.doc.Mail(o.report.company.Name)
	mail.Heading = v.Name
	if title := o.report.doc.Title; title != v.Name {
		mail.Intro = append([]string{title}, mail.Intro...)
	}
	why := "Sent " + v.often() + "."
	if o.askedFor != "" {
		why = "Sent on request."
	}
	mail.Footer = append(o.report.company.Signature(), why+" To change or stop this report, open Reports, Email schedules, or ask "+o.report.company.Name+".")
	html, text, err := mail.Render()
	if err != nil {
		return err
	}
	for _, to := range v.Recipients {
		if _, err := s.deps.Mail.Enqueue(ctx, mailqueue.Mail{
			DedupeKey: "report:" + v.ID + ":" + o.key + ":" + to,
			Kind:      mailKind, EntityType: mailRecord, EntityID: runID,
			To: to, FromName: o.report.company.Name, ReplyTo: o.report.company.Email,
			Subject: mailqueue.SingleLine(o.report.company.Name + ": " + v.Name + ", " + o.report.doc.Period),
			HTML:    html, Text: text, Attachments: slices.Clone(o.report.files),
		}); err != nil {
			return fmt.Errorf("schedules: queue a report: %w", err)
		}
	}
	return nil
}

// stillWanted drops an email whose schedule was deleted or paused before it
// left.
func (s *Service) stillWanted(ctx context.Context, m mailqueue.Stored) (bool, error) {
	var wanted bool
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM report_schedule_runs r
		JOIN report_schedules s ON s.tenant_id = r.tenant_id AND s.id = r.schedule_id
		WHERE r.tenant_id = $1 AND r.id = $2 AND (s.is_active OR r.requested_by_id IS NOT NULL))`, m.TenantID, m.EntityID).Scan(&wanted)
	if err != nil {
		return false, fmt.Errorf("schedules: read the run of an email: %w", err)
	}
	return wanted, nil
}

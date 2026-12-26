package jobs

import (
	"context"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

// AdvisoryLockKeyStockReservationExpiry gates the stock-reservation expiry job.
const AdvisoryLockKeyStockReservationExpiry int64 = 0x6c62_6a6f_6208

// AdvisoryLockKeyJournalRequestRetry gates finance's journal request retry job
// (it took over the POS sale-journal retry and keeps its key).
const AdvisoryLockKeyJournalRequestRetry int64 = 0x6c62_6a6f_620a

// AdvisoryLockKeyQuotationExpiry gates the sales quotation-expiry job.
const AdvisoryLockKeyQuotationExpiry int64 = 0x6c62_6a6f_620d

// AdvisoryLockKeyERPMonitors gates the ERP monitors (overdue invoices and
// tasks, approval escalation and reminders): a replica that does not get it
// skips the tick, so an escalation is not sent once per replica.
const AdvisoryLockKeyERPMonitors int64 = 0x6c62_6a6f_620e

// AdvisoryLockKeyScheduledReports gates the scheduled report email.
const AdvisoryLockKeyScheduledReports int64 = 0x6c62_6a6f_620f

// AdvisoryLockKeyGiftCardBreakage gates the gift card breakage run.
const AdvisoryLockKeyGiftCardBreakage int64 = 0x6c62_6a6f_6210

// AdvisoryLockKeyStockValueDays gates the recording of closing stock values.
const AdvisoryLockKeyStockValueDays int64 = 0x6c62_6a6f_6217

// AdvisoryLockKeyEmploymentDay gates the job that applies planned pay and job
// changes and ends employments whose last working day is over.
const AdvisoryLockKeyEmploymentDay int64 = 0x6c62_6a6f_6240

// AdvisoryLockKeyWorkspaceCopies gates the making of workspace copies.
const AdvisoryLockKeyWorkspaceCopies int64 = 0x6c62_6a6f_6250

// AdvisoryLockKeyWorkspaceErasure gates the erasure of deleted workspaces.
const AdvisoryLockKeyWorkspaceErasure int64 = 0x6c62_6a6f_6219

// AdvisoryLockKeyPrivacyErasures gates finishing the erasure of people.
const AdvisoryLockKeyPrivacyErasures int64 = 0x6c62_6a6f_621a

// AdvisoryLockKeyFileImports gates the running and undoing of file imports.
const AdvisoryLockKeyFileImports int64 = 0x6c62_6a6f_621b

// AdvisoryLockKeyReportSchedules gates the reports companies send on a
// schedule of their own.
const AdvisoryLockKeyReportSchedules int64 = 0x6c62_6a6f_6290

// AdvisoryLockKeyJoinedCustomers gates collecting what still came in for a
// customer card after it was joined to another.
const AdvisoryLockKeyJoinedCustomers int64 = 0x6c62_6a6f_6315

// AdvisoryLockKeySegments serializes working out who is in each customer
// segment.
const AdvisoryLockKeySegments int64 = 0x6c62_6a6f_6316

// AdvisoryLockKeyCampaigns serializes writing the next mails of the email
// campaigns that are going out.
const AdvisoryLockKeyCampaigns int64 = 0x6c62_6a6f_6318

// AdvisoryLockKeyOnlineOrderPayments serializes looking after the online
// orders whose guests pay on the page: unpaid ones that ran out of time and
// refunds that did not go through.
const AdvisoryLockKeyOnlineOrderPayments int64 = 0x6c62_6a6f_6319

// RunPeriodicLocked is RunPeriodic whose ticks run on exactly one replica: each
// tick takes the job's Postgres advisory lock (non-blocking) and is skipped on
// the replicas that do not get it. With a nil db (tests) the lock is a no-op.
func RunPeriodicLocked(
	ctx context.Context,
	db dbpkg.Pool,
	jobKey string,
	lockKey int64,
	interval time.Duration,
	loopStartedEvent, loopStoppedEvent string,
	job func(context.Context),
) {
	RunPeriodic(ctx, jobKey, interval, loopStartedEvent, loopStoppedEvent, func() {
		if _, err := withJobLock(ctx, db, jobKey, lockKey, job); err != nil {
			recordJobLockFailure(ctx, jobKey, err, nil)
		}
	})
}

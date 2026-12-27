package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// Automatic reminders go out in the company's working day.
	remindersFromHour = 9
	remindersToHour   = 17
	// An automatic reminder that failed is tried again the next day, this many
	// times in all.
	reminderAttempts   = 3
	reminderRetryAfter = 20 * time.Hour
)

// errReminderNotDue says that the reminder does not have to go, or no longer:
// a rule of the company keeps it back, or someone has written to the customer.
var errReminderNotDue = errors.New("reminder not due")

// SendDueReminders emails the reminders due today to the company's late
// payers, when the company asked for that, and answers how many went.
func (s *DefaultService) SendDueReminders(ctx context.Context, tenantID, companyID string, now time.Time) (int, error) {
	if s.deps.EmailSvc == nil || !s.deps.EmailSvc.Available() {
		return 0, nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	company, err := s.collectionCompany(ctx, now)
	if err != nil || !company.settings.Automatic {
		return 0, err
	}
	items, err := s.financeRepo.OpenItems(ctx, company.TenantID, company.CompanyID, types.SideReceivable, company.now)
	if err != nil {
		return 0, err
	}
	docs := make([]collections.Doc, len(items))
	for i, it := range items {
		docs[i] = collections.NewDoc(it.ID, it.Number, it.PartyID, it.Date, it.DueDate, it.Amount, company.loc, company.today)
	}
	accounts, _ := collections.Build(docs, company.today, company.settings.Policy, 1, money.Decimals(company.base))
	var customerIDs []string
	for _, account := range accounts {
		if account.PartyID != "" && account.DaysOverdue >= company.settings.Policy.ReminderDays {
			customerIDs = append(customerIDs, account.PartyID)
		}
	}
	if len(customerIDs) == 0 {
		return 0, nil
	}
	activity, err := s.CollectionActivity(ctx, company.TenantID, company.CompanyID, customerIDs)
	if err != nil {
		return 0, err
	}
	sent := 0
	var failures []error
	for _, account := range accounts {
		if !slices.Contains(customerIDs, account.PartyID) || remindersPaused(activity[account.PartyID].Contact, company.today) {
			continue
		}
		switch err := s.sendDueReminder(ctx, company, account); {
		case err == nil:
			sent++
		case !errors.Is(err, errReminderNotDue):
			failures = append(failures, fmt.Errorf("customer %s: %w", account.PartyID, err))
		}
	}
	return sent, errors.Join(failures...)
}

func (s *DefaultService) sendDueReminder(ctx context.Context, company *collectionCompany, account collections.Account) error {
	oldest := account.Invoices[0].ID
	stage, err := s.nextReminder(ctx, company, account.PartyID, oldest, account.DaysOverdue)
	if err != nil {
		return err
	}
	draft, notice, err := s.collectionDraft(ctx, company, types.CollectionNoticeRequest{CustomerID: account.PartyID, Stage: stage})
	if apperr.IsNotFound(err) {
		return errReminderNotDue
	}
	if err != nil {
		return err
	}
	if notice.ToEmail == "" || notice.OldestInvoiceID != oldest {
		return errReminderNotDue
	}
	if notice.ToEmail, err = noticeAddresses(notice.ToEmail); err != nil {
		return errReminderNotDue
	}
	if err := s.actions.Ask(ctx, "sendCollectionNotice", map[string]any{"customer_id": notice.CustomerID, "stage": stage}); err != nil {
		if rulehooks.IsRefusal(err) {
			return errReminderNotDue
		}
		return err
	}
	notice.Automatic = true
	notice.DedupeKey = "auto|" + notice.CustomerID + "|" + stage + "|" + oldest
	_, err = s.deliverNotice(ctx, company, draft, notice, func(ctx context.Context, kept *types.CollectionNotice) error {
		if kept != nil && (kept.Status != types.NoticeFailed || kept.Attempts >= reminderAttempts || company.now.Sub(kept.UpdatedAt) < reminderRetryAfter) {
			return errReminderNotDue
		}
		// Someone may have written to the customer since the list was read.
		again, err := s.nextReminder(ctx, company, notice.CustomerID, oldest, account.DaysOverdue)
		if err == nil && again != stage {
			err = errReminderNotDue
		}
		return err
	})
	return err
}

func (s *DefaultService) nextReminder(ctx context.Context, company *collectionCompany, customerID, oldest string, daysOverdue int) (string, error) {
	notices, err := s.financeRepo.CollectionNotices(ctx, company.TenantID, company.CompanyID, []string{customerID}, noticeHistory, false)
	if err != nil {
		return "", err
	}
	notices = slices.DeleteFunc(notices, func(n types.CollectionNotice) bool { return !passedReminder(n) })
	if stage := dueStage(company.settings.Policy, oldest, daysOverdue, notices, company.today, company.loc); stage != "" {
		return stage, nil
	}
	return "", errReminderNotDue
}

// passedReminder reports whether the next stage follows n: it went, it may have
// gone when the server stopped while sending it, or its tries are used up.
func passedReminder(n types.CollectionNotice) bool {
	return n.Status != types.NoticeFailed || (n.Automatic && n.Attempts >= reminderAttempts)
}

// dueStage is the reminder to send for a customer's oldest unpaid invoice: the
// first of the stages it has reached that did not pass for it yet, "" when
// there is none. A stage waits after the last reminder as many days as the
// policy puts between the two, so switching automatic reminders on over old
// debts, or running late, never sends two at once.
func dueStage(policy collections.Policy, oldest string, daysOverdue int, sent []types.CollectionNotice, today time.Time, loc *time.Location) string {
	starts := map[string]int{
		collections.StageReminder: policy.ReminderDays, collections.StageSecondNotice: policy.SecondNoticeDays, collections.StageFinalNotice: policy.FinalNoticeDays,
	}
	reached := 0
	for i, stage := range collections.NoticeStages {
		for _, n := range sent {
			if n.OldestInvoiceID == oldest && n.Stage == stage {
				reached = i + 1
			}
		}
	}
	if reached >= len(collections.NoticeStages) {
		return ""
	}
	stage := collections.NoticeStages[reached]
	if daysOverdue < starts[stage] {
		return ""
	}
	gap := policy.SecondNoticeDays - policy.ReminderDays
	if stage == collections.StageFinalNotice {
		gap = policy.FinalNoticeDays - policy.SecondNoticeDays
	}
	for _, n := range sent {
		at := n.CreatedAt
		if n.SentAt != nil {
			at = *n.SentAt
		}
		if today.Sub(companyday.Date(at, loc)) < time.Duration(gap)*24*time.Hour {
			return ""
		}
	}
	return stage
}

// remindersPaused reports whether what the customer last said holds automatic
// reminders back: an open dispute, or a promise whose day has not passed.
func remindersPaused(last *plugincaps.CollectionContact, today time.Time) bool {
	if last == nil {
		return false
	}
	switch last.Outcome {
	case plugincaps.CollectionDisputed:
		return true
	case plugincaps.CollectionPromised:
		day, err := time.Parse(time.DateOnly, last.PromisedDate)
		return err == nil && !day.Before(today)
	}
	return false
}

// CollectionRemindersJob sends each company's due reminders in its own working
// day. Every reminder is kept under a key before it is sent, so another run
// sends nothing twice.
type CollectionRemindersJob struct {
	pool          db.Pool
	svc           Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// NewCollectionRemindersJob builds the job. pool must reach every tenant.
func NewCollectionRemindersJob(pool db.Pool, svc Service, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *CollectionRemindersJob {
	return &CollectionRemindersJob{pool: pool, svc: svc, pluginEnabled: pluginEnabled, now: time.Now}
}

// Run sends what is due now. One company's failure does not stop the others.
func (j *CollectionRemindersJob) Run(ctx context.Context) {
	if err := j.RunAt(ctx, j.now()); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "finance.collection_reminders.failed", logging.ErrorAttr(err))
	}
}

// RunAt is Run as of now.
func (j *CollectionRemindersJob) RunAt(ctx context.Context, now time.Time) error {
	companies, err := financerepo.CompaniesWithOverdueInvoices(ctx, j.pool)
	if err != nil {
		return fmt.Errorf("list companies with late payers: %w", err)
	}
	sent := 0
	var failures []error
	for _, c := range companies {
		hour := now.In(companyday.LocationNamed(c.Timezone)).Hour()
		if hour < remindersFromHour || hour >= remindersToHour || !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, c.TenantID, c.CompanyID, "finance") {
			continue
		}
		n, err := j.svc.SendDueReminders(ctx, c.TenantID, c.CompanyID, now)
		sent += n
		if err != nil {
			failures = append(failures, fmt.Errorf("company %s: %w", c.CompanyID, err))
		}
	}
	if sent > 0 {
		logging.InfraEvent(ctx, slog.LevelInfo, "finance.collection_reminders.sent", slog.Int("reminders", sent))
	}
	return errors.Join(failures...)
}

func (s *DefaultService) collectionContacts(ctx context.Context) (plugincaps.CollectionContactsPort, bool, error) {
	return pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CollectionContactsCapability)
}

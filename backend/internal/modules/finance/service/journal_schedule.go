package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What a manual journal does by itself: it repeats (copies written by the
// daily job, drafts unless they are to be posted) and it reverses on a day set
// ahead. JournalScheduleJob acts on both.

const (
	// journalSchedulesLimit bounds each list getJournalSchedules returns.
	journalSchedulesLimit = 500
	upcomingCopies        = 3
)

type journalScheduleStore interface {
	LockJournalSchedule(ctx context.Context, tenantID, companyID, journalID string) (*types.JournalSchedule, error)
	SaveJournalRecurrence(ctx context.Context, tenantID, companyID string, s *types.JournalSchedule) error
	ClearJournalRecurrence(ctx context.Context, tenantID, companyID, journalID string) error
	SaveJournalReversalDay(ctx context.Context, tenantID, companyID, journalID string, day *time.Time) error
	ClaimScheduledPost(ctx context.Context, tenantID, companyID, journalID string) (bool, error)
	SaveScheduleProblem(ctx context.Context, tenantID, companyID, journalID, problem string) error
	JournalSchedules(ctx context.Context, tenantID, companyID string, limit int) (repeating, unposted, reversals []*types.JournalSchedule, err error)
}

func (s *DefaultService) journalSchedules() (journalScheduleStore, error) {
	if store, ok := s.financeRepo.(journalScheduleStore); ok {
		return store, nil
	}
	return nil, errors.New("finance: journal schedules need the Postgres finance repository")
}

func scheduleDay(field, raw string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, apperr.Validation(field + " must be a YYYY-MM-DD date").WithDetails(map[string]any{"field": field})
	}
	return d, nil
}

// checkSchedulable refuses a journal that cannot be given a schedule.
func checkSchedulable(j *types.JournalSchedule, id string) error {
	if j == nil {
		return apperr.NotFound("JournalEntry", id)
	}
	if j.SystemPosting {
		return apperr.Conflict("this journal was posted by its source document, so it cannot repeat or reverse by itself")
	}
	switch {
	case j.Status == "draft", j.Status == journalStatusPending, j.Status == "posted":
		return nil
	case j.Status == "reversed" && j.AutoReverseOn != nil:
		return nil
	}
	return apperr.Conflict(fmt.Sprintf("a %s journal cannot be scheduled", j.Status))
}

// SetJournalRecurrence repeats a manual journal: the daily job writes a copy
// for each date from next_date to end_date. Copies are drafts unless auto_post
// is set, which needs the permission to post and takes effect once the journal
// itself is posted.
func (s *DefaultService) SetJournalRecurrence(ctx context.Context, req types.SetJournalRecurrenceRequest) (*types.JournalScheduleView, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SetJournalRecurrence")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "SetJournalRecurrence")

	frequency := strings.ToLower(strings.TrimSpace(req.Frequency))
	if !financerepo.ValidRecurringFrequency(frequency) {
		return nil, apperr.Validation("a journal repeats monthly, quarterly or yearly").WithDetails(map[string]any{"field": "frequency"})
	}
	next, err := scheduleDay("next_date", req.NextDate)
	if err != nil {
		return nil, err
	}
	var end *time.Time
	if strings.TrimSpace(req.EndDate) != "" {
		d, err := scheduleDay("end_date", req.EndDate)
		if err != nil {
			return nil, err
		}
		if d.Before(next) {
			return nil, apperr.Validation("the last date is before the next one").WithDetails(map[string]any{"field": "end_date"})
		}
		end = &d
	}
	if req.LastAmount < 0 || (req.LastAmount > 0 && end == nil) {
		return nil, apperr.Validation("a last amount needs an end date and is more than zero").WithDetails(map[string]any{"field": "last_amount"})
	}
	if req.AutoPost {
		if s.authz == nil {
			return nil, apperr.ServiceUnavailable("authorization is unavailable")
		}
		if err := s.authz.CheckPermission(ctx, "journalentry", plugincaps.ActionCreate); err != nil {
			return nil, err
		}
	}
	return s.changeJournalSchedule(ctx, req.JournalID, func(txCtx context.Context, store journalScheduleStore, resolved tenant.ResolvedScope, j *types.JournalSchedule) error {
		if j.SourceID != "" {
			return apperr.Conflict("this journal is itself a copy of a repeating journal; change that one")
		}
		if !next.After(j.JournalDate) {
			return apperr.Validation("the next date must be after the journal's own date").WithDetails(map[string]any{"field": "next_date"})
		}
		if req.LastAmount > 0 {
			decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
			if err != nil {
				return err
			}
			if _, whole := ledgerMinor(req.LastAmount, decimals); !whole {
				return apperr.Validation("the last amount has more decimals than the company currency").WithDetails(map[string]any{"field": "last_amount"})
			}
			var lines []map[string]any
			if err := json.Unmarshal(j.Entries, &lines); err != nil {
				return fmt.Errorf("read journal entries: %w", err)
			}
			if !financerepo.OneDebitOneCredit(lines) {
				return apperr.Validation("a last amount needs a journal of one debit and one credit").WithDetails(map[string]any{"field": "last_amount"})
			}
			j.LastAmount = money.Round(req.LastAmount, decimals)
		} else {
			j.LastAmount = 0
		}
		j.Anchor = financerepo.RecurringScheduleAnchor(next, j.JournalDate, j.NextDate, j.Anchor)
		j.Recurring, j.Frequency, j.NextDate, j.EndDate, j.AutoPost = true, frequency, &next, end, req.AutoPost
		if err := store.SaveJournalRecurrence(txCtx, resolved.TenantID, resolved.CompanyID, j); err != nil {
			return fmt.Errorf("save the repeat: %w", err)
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, "JournalEntry", j.JournalID, "repeat", map[string]any{
			"frequency": frequency, "next_date": next.Format(time.DateOnly), "end_date": dayText(end),
			"auto_post": j.AutoPost, "last_amount": j.LastAmount,
		})
	})
}

// StopJournalRecurrence stops a journal repeating. Copies already written stay;
// a journal that does not repeat is left as it is.
func (s *DefaultService) StopJournalRecurrence(ctx context.Context, req types.StopJournalRecurrenceRequest) (*types.JournalScheduleView, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.StopJournalRecurrence")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "StopJournalRecurrence")

	return s.changeJournalSchedule(ctx, req.JournalID, func(txCtx context.Context, store journalScheduleStore, resolved tenant.ResolvedScope, j *types.JournalSchedule) error {
		if !j.Recurring {
			return nil
		}
		was := map[string]any{
			"frequency": j.Frequency, "next_date": dayText(j.NextDate), "end_date": dayText(j.EndDate), "auto_post": j.AutoPost,
		}
		if err := store.ClearJournalRecurrence(txCtx, resolved.TenantID, resolved.CompanyID, j.JournalID); err != nil {
			return fmt.Errorf("stop the repeat: %w", err)
		}
		j.Recurring, j.Frequency, j.NextDate, j.EndDate, j.AutoPost, j.LastAmount = false, "", nil, nil, false, 0
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, "JournalEntry", j.JournalID, "stop_repeat", was)
	})
}

// SetJournalReversalDate sets the day a manual journal reverses by itself once
// it is posted, or cancels it with a blank day. reverseJournal still reverses
// it sooner.
func (s *DefaultService) SetJournalReversalDate(ctx context.Context, req types.SetJournalReversalDateRequest) (*types.JournalScheduleView, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SetJournalReversalDate")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "SetJournalReversalDate")

	var day *time.Time
	if strings.TrimSpace(req.ReverseOn) != "" {
		d, err := scheduleDay("reverse_on", req.ReverseOn)
		if err != nil {
			return nil, err
		}
		day = &d
	}
	return s.changeJournalSchedule(ctx, req.JournalID, func(txCtx context.Context, store journalScheduleStore, resolved tenant.ResolvedScope, j *types.JournalSchedule) error {
		if j.Status == "reversed" {
			return apperr.Conflict("this journal is already reversed")
		}
		if dayText(day) == dayText(j.AutoReverseOn) {
			return nil
		}
		if day != nil {
			if err := checkAutoReverseDay(*day, j.JournalDate); err != nil {
				return err
			}
			// The daily job has no user, so not even an administrator's override applies.
			override, err := s.checkPostingPeriod(txCtx, resolved.TenantID, resolved.CompanyID, *day)
			if err != nil {
				return err
			}
			if override != nil {
				return apperr.Validation("that day falls in a closed fiscal period").WithDetails(map[string]any{"field": "reverse_on"})
			}
		}
		was := dayText(j.AutoReverseOn)
		if err := store.SaveJournalReversalDay(txCtx, resolved.TenantID, resolved.CompanyID, j.JournalID, day); err != nil {
			return fmt.Errorf("save the reversal day: %w", err)
		}
		j.AutoReverseOn, j.Problem = day, ""
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, "JournalEntry", j.JournalID, "reverse_on",
			map[string]any{"reverse_on": dayText(day), "was": was})
	})
}

func checkAutoReverseDay(day, journalDate time.Time) error {
	if day.Format(time.DateOnly) <= journalDate.Format(time.DateOnly) {
		return apperr.Validation("a journal reverses on a day after its own date").WithDetails(map[string]any{"field": "auto_reverse_on"})
	}
	return nil
}

func (s *DefaultService) changeJournalSchedule(ctx context.Context, journalID string, change func(context.Context, journalScheduleStore, tenant.ResolvedScope, *types.JournalSchedule) error) (*types.JournalScheduleView, error) {
	journalID = strings.TrimSpace(journalID)
	if journalID == "" {
		return nil, apperr.Validation("journal_id is required")
	}
	store, err := s.journalSchedules()
	if err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out types.JournalScheduleView
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		j, err := store.LockJournalSchedule(txCtx, resolved.TenantID, resolved.CompanyID, journalID)
		if err != nil {
			return fmt.Errorf("lock journal: %w", err)
		}
		if err := checkSchedulable(j, journalID); err != nil {
			return err
		}
		before, err := s.Repo().Get(txCtx, "JournalEntry", journalID)
		if err != nil {
			return fmt.Errorf("read journal: %w", err)
		}
		if err := change(txCtx, store, resolved, j); err != nil {
			return err
		}
		if err := s.announce(txCtx, "JournalEntry", journalID, "", before, nil); err != nil {
			return err
		}
		out = journalScheduleView(j)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	return &out, nil
}

// GetJournalSchedules lists the company's repeating journals, their copies
// still to be posted, and the posted journals waiting to reverse themselves.
func (s *DefaultService) GetJournalSchedules(ctx context.Context, _ struct{}) (*types.JournalSchedules, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetJournalSchedules")
	defer span.End()

	store, err := s.journalSchedules()
	if err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	repeating, unposted, reversals, err := store.JournalSchedules(ctx, resolved.TenantID, resolved.CompanyID, journalSchedulesLimit+1)
	if err != nil {
		return nil, fmt.Errorf("list journal schedules: %w", err)
	}
	out := &types.JournalSchedules{Today: localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID)).Format(time.DateOnly)}
	views := func(rows []*types.JournalSchedule) []types.JournalScheduleView {
		if len(rows) > journalSchedulesLimit {
			rows, out.Truncated = rows[:journalSchedulesLimit], true
		}
		list := make([]types.JournalScheduleView, len(rows))
		for i, row := range rows {
			list[i] = journalScheduleView(row)
		}
		return list
	}
	out.Repeating, out.Unposted, out.Reversals = views(repeating), views(unposted), views(reversals)
	return out, nil
}

func dayText(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

func journalScheduleView(j *types.JournalSchedule) types.JournalScheduleView {
	v := types.JournalScheduleView{
		JournalID: j.JournalID, JournalNumber: j.JournalNumber, Description: j.Description, Status: j.Status,
		JournalDate: j.JournalDate.Format(time.DateOnly), Amount: j.Amount, SourceID: j.SourceID,
		ReverseOn: dayText(j.AutoReverseOn), Problem: j.Problem, LastWritten: dayText(j.LastWritten),
	}
	if !j.Recurring || j.NextDate == nil {
		return v
	}
	v.Frequency, v.EndDate, v.AutoPost, v.LastAmount = j.Frequency, dayText(j.EndDate), j.AutoPost, j.LastAmount
	for _, d := range financerepo.RecurringDates(*j.NextDate, j.EndDate, j.Frequency, financerepo.RecurringScheduleAnchor(*j.NextDate, j.JournalDate, j.NextDate, j.Anchor), upcomingCopies) {
		v.Upcoming = append(v.Upcoming, d.Format(time.DateOnly))
	}
	if v.Finished = len(v.Upcoming) == 0; !v.Finished {
		v.NextDate = v.Upcoming[0]
	}
	return v
}

// AnnounceScheduledCopy tells of a copy that the job wrote from a repeating
// journal, like any journal somebody writes: a rule of the company may refuse it.
func (s *DefaultService) AnnounceScheduledCopy(txCtx context.Context, journalID string) error {
	row, err := s.Repo().Get(txCtx, "JournalEntry", journalID)
	if err != nil {
		return fmt.Errorf("read the copy: %w", err)
	}
	return crud.PublishCreated(txCtx, "JournalEntry", journalID, row)
}

// ScheduledCopiesFailed keeps on a repeating journal why the job did not copy it.
func (s *DefaultService) ScheduledCopiesFailed(ctx context.Context, j types.ScheduledJournal, err error) error {
	store, storeErr := s.journalSchedules()
	if storeErr != nil {
		return errors.Join(err, storeErr)
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: j.TenantID, CompanyID: j.CompanyID})
	return s.scheduleOutcome(ctx, store, j, "This journal was not repeated by itself: ", err)
}

// PostScheduledCopy posts a copy the recurring job marked to be posted, or
// sends it to its approval chain. It is false when the copy is no longer the
// job's to post. A copy that cannot be posted stays a draft and says why.
func (s *DefaultService) PostScheduledCopy(ctx context.Context, j types.ScheduledJournal) (bool, error) {
	store, err := s.journalSchedules()
	if err != nil {
		return false, err
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: j.TenantID, CompanyID: j.CompanyID})
	claimed := false
	_, err = s.postJournal(ctx, j.JournalID, func(txCtx context.Context) (bool, error) {
		var err error
		claimed, err = store.ClaimScheduledPost(txCtx, j.TenantID, j.CompanyID, j.JournalID)
		return claimed, err
	})
	return claimed && err == nil, s.scheduleOutcome(ctx, store, j, "This copy was not posted by itself: ", err)
}

// ReverseScheduledJournal reverses a posted journal on the day set for it. It
// is false when that day was changed or the journal reversed since the job
// read it. One that cannot be reversed says why and is tried again the next day.
func (s *DefaultService) ReverseScheduledJournal(ctx context.Context, j types.ScheduledJournal) (bool, error) {
	store, err := s.journalSchedules()
	if err != nil {
		return false, err
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: j.TenantID, CompanyID: j.CompanyID})
	out, err := s.reverseJournal(ctx, types.ReverseJournalRequest{
		JournalID: j.JournalID, ReversalDate: j.Day.Format(time.DateOnly), Reason: "Reversed on the day set for it",
	}, true)
	return out != nil && err == nil, s.scheduleOutcome(ctx, store, j, "This journal was not reversed by itself: ", err)
}

// scheduleOutcome records a refusal (a closed period, an inactive account) on
// the journal, where a person will see it, and returns any other failure for
// the job to report and retry.
func (s *DefaultService) scheduleOutcome(ctx context.Context, store journalScheduleStore, j types.ScheduledJournal, what string, err error) error {
	if err == nil {
		return nil
	}
	if !apperr.IsClientStatus(err) {
		return err
	}
	problem := what + apperr.ClientMessage(err)
	saveErr := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		locked, err := store.LockJournalSchedule(txCtx, j.TenantID, j.CompanyID, j.JournalID)
		if err != nil || locked == nil {
			return err
		}
		before, err := s.Repo().Get(txCtx, "JournalEntry", j.JournalID)
		if err != nil {
			return fmt.Errorf("read journal: %w", err)
		}
		if err := store.SaveScheduleProblem(txCtx, j.TenantID, j.CompanyID, j.JournalID, problem); err != nil {
			return err
		}
		return s.announce(txCtx, "JournalEntry", j.JournalID, "", before, nil)
	})
	if saveErr != nil {
		return errors.Join(err, saveErr)
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	return nil
}

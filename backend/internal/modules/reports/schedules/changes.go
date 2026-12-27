package schedules

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

const scheduleRecord = "ReportSchedule"

// record is the schedule as the audit log and the company's workflows read it.
func (v *stored) record() map[string]any {
	if v == nil {
		return nil
	}
	return map[string]any{
		"id": v.ID, "name": v.Name, "report": v.Report, "period": v.Period, "frequency": v.Frequency,
		"weekday": v.Weekday, "month_day": v.MonthDay, "send_time": v.Time, "time_zone": v.TimeZone,
		"recipients": v.Recipients, "is_active": v.Active, "runs_as_id": v.runsAs, "next_run_at": v.nextRunAt,
	}
}

// change writes a schedule together with its audit entry and its event: a
// schedule decides who is sent the company's figures. before is nil for a new
// one and after for one that goes; write reports whether it changed anything.
func (s *Service) change(ctx context.Context, action string, before, after *stored, write func(context.Context) (bool, error)) error {
	return postgres.WithAudit(ctx, s.deps.DB, func(ctx context.Context) (*audit.Entry, error) {
		if changed, err := write(ctx); err != nil || !changed {
			return nil, err
		}
		was, is, of := before.record(), after.record(), after
		var err error
		switch {
		case before == nil:
			err = crud.PublishCreated(ctx, scheduleRecord, of.ID, is)
		case after == nil:
			of = before
			err = crud.PublishDeleted(ctx, scheduleRecord, of.ID, was)
		default:
			err = crud.PublishUpdated(ctx, scheduleRecord, of.ID, was, is)
		}
		if err != nil {
			return nil, err
		}
		entry := audit.NewEntry(ctx, scheduleRecord, of.ID, action)
		entry.EntityName, entry.Changes = of.Name, audit.Diff(was, is)
		if after == nil {
			entry.Metadata = map[string]any{"report": of.Report, "recipients": of.Recipients}
		}
		return &entry, nil
	})
}

// announceFailure tells the company's workflows that a report was not sent:
// otherwise only who opens the page finds out.
func announceFailure(ctx context.Context, v stored, runID string, o outcome) error {
	return crud.PublishCreated(ctx, mailRecord, runID, map[string]any{
		"id": runID, "schedule_id": v.ID, "schedule_name": v.Name, "report": v.Report, "recipients": v.Recipients,
		"runs_as_id": v.runsAs, "due_at": o.due, "failed": true, "error": o.reason,
	})
}

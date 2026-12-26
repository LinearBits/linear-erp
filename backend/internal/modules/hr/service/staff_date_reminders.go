package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// StaffDatesNotification is the type of the reminders, by which each person
// mutes them or has them emailed too.
const StaffDatesNotification = "staff_dates"

// remindAt are the days before a date on which it is announced; the last is
// the day itself.
var remindAt = []int{60, 30, 7, 0}

const (
	// remindLate is how long after a date it is still announced: a date that
	// passed longer ago is on the list, and nobody is told of it again.
	remindLate = 7
	// datesNamed is how many dates one notification names.
	datesNamed = 5
	staffPage  = 200
)

const companiesWithStaffSQL = `
SELECT DISTINCT e.tenant_id::text, e.company_id::text FROM employees e
JOIN tenants t ON t.id = e.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
JOIN companies c ON c.id = e.company_id AND c.tenant_id = e.tenant_id AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
WHERE e.deleted_at IS NULL AND NOT COALESCE(e.archived, false)
	AND LOWER(COALESCE(e.employment_status, 'active')) NOT IN ('terminated', 'resigned')
ORDER BY 1, 2`

// RemindEveryCompany announces the dates that reached a reminder day, in every
// company with staff that is not closed or suspended. enabled, when set, skips
// tenants without the HR module.
// A company that fails does not stop the others.
func (s *StaffRecords) RemindEveryCompany(ctx context.Context, pool db.Pool, enabled func(ctx context.Context, tenantID, pluginID string) bool) error {
	if pool == nil {
		return nil
	}
	rows, err := pool.Query(tenant.BypassContext(ctx), companiesWithStaffSQL)
	if err != nil {
		return fmt.Errorf("list companies with staff: %w", err)
	}
	var scopes []tenant.Scope
	for rows.Next() {
		var sc tenant.Scope
		if err := rows.Scan(&sc.TenantID, &sc.CompanyID); err != nil {
			rows.Close()
			return err
		}
		scopes = append(scopes, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var failed []error
	for _, sc := range scopes {
		if enabled != nil && !enabled(ctx, sc.TenantID, "hr") {
			continue
		}
		if _, err := s.Remind(tenant.WithScope(ctx, sc)); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "hr.staff_dates.scope_failed", logging.ErrorAttr(err),
				slog.String("tenant_id", sc.TenantID), slog.String("company_id", sc.CompanyID))
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// Remind announces the scoped company's dates that reached a reminder day and
// were not announced for it yet: to each employee their own, and to the people
// who handle documents the dates of the staff they look after, in one
// notification each. It returns how many dates were announced.
func (s *StaffRecords) Remind(ctx context.Context) (int, error) {
	notes := crud.Get("Notification")
	if notes == nil {
		return 0, nil
	}
	today := s.companyToday(ctx)
	dates, err := s.staffDates(ctx, today, remindAt[0], "")
	if err != nil || len(dates) == 0 {
		return 0, err
	}
	announced := 0
	err = s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		due, err := s.claimReminders(ctx, dates)
		announced = len(due)
		if err != nil || len(due) == 0 {
			return err
		}
		own := map[string][]types.StaffDate{}
		for _, d := range due {
			if d.UserID != "" {
				own[d.UserID] = append(own[d.UserID], d)
			}
		}
		for user, theirs := range own {
			if err := notifyStaffDates(ctx, notes, user, "/hr/me", ownDatesText(theirs)); err != nil {
				return err
			}
		}
		return s.notifyHandlers(ctx, notes, due)
	})
	return announced, err
}

// claimReminders records the reminder each date is due for and returns the
// dates that had not had it.
func (s *StaffRecords) claimReminders(ctx context.Context, dates []types.StaffDate) ([]types.StaffDate, error) {
	scope := tenant.FromContext(ctx)
	q := postgres.Querier(ctx, s.deps.DB)
	var due []types.StaffDate
	for _, d := range dates {
		mark, ok := reminderDay(d.DaysLeft)
		if !ok {
			continue
		}
		tag, err := q.Exec(ctx, `
			INSERT INTO staff_date_reminders (tenant_id, company_id, kind, record_id, due_on, days_before)
			VALUES ($1::uuid, $2, $3, $4, $5::date, $6) ON CONFLICT DO NOTHING`,
			scope.TenantID, scope.CompanyID, d.Kind, d.RecordID, d.DueOn, mark)
		if err != nil {
			return nil, fmt.Errorf("record staff date reminder: %w", err)
		}
		if tag.RowsAffected() > 0 {
			due = append(due, d)
		}
	}
	return due, nil
}

// reminderDay is the reminder a date with daysLeft to go is in: the nearest of
// remindAt it has reached.
func reminderDay(daysLeft int) (int, bool) {
	if daysLeft < -remindLate || daysLeft > remindAt[0] {
		return 0, false
	}
	mark := remindAt[0]
	for _, day := range remindAt {
		if daysLeft <= day {
			mark = day
		}
	}
	return mark, true
}

// notifyHandlers tells everyone in the company who handles documents about the
// dates of the employees they may open, their own left out.
func (s *StaffRecords) notifyHandlers(ctx context.Context, notes crud.Service, due []types.StaffDate) error {
	scope := tenant.FromContext(ctx)
	users, err := s.companyUsers(ctx)
	if err != nil {
		return err
	}
	for _, user := range users {
		userCtx, err := plugincaps.ContextForUser(ctx, s.authz(), plugincaps.AuthorizeRequest{
			UserID: user, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		})
		if errors.Is(err, plugincaps.ErrUserContextUnavailable) {
			return err
		}
		if err != nil || userCtx == nil || !s.handlesPapers(userCtx) {
			continue
		}
		visible, err := s.visibleDates(userCtx, slices.DeleteFunc(slices.Clone(due), func(d types.StaffDate) bool { return d.UserID == user }))
		if err != nil {
			return err
		}
		if len(visible) == 0 {
			continue
		}
		if err := notifyStaffDates(ctx, notes, user, "/hr/expiring", staffDatesText(visible)); err != nil {
			return err
		}
	}
	return nil
}

// companyUsers are the users who may sign in and have a role in the scoped
// company, or in all of the tenant's.
func (s *StaffRecords) companyUsers(ctx context.Context) ([]string, error) {
	var users []string
	for _, company := range []any{tenant.FromContext(ctx).CompanyID, nil} {
		for offset := int32(0); ; {
			rows, total, err := s.deps.CRUD.List(ctx, "UserRole", map[string]any{"is_active": true, "company_id": company}, staffPage, offset)
			if err != nil {
				return nil, fmt.Errorf("list the company's users: %w", err)
			}
			for _, row := range rows {
				if id := conv.AsString(row["member_id"]); id != "" && !slices.Contains(users, id) {
					users = append(users, id)
				}
			}
			offset += int32(len(rows)) //nolint:gosec // at most staffPage rows
			if len(rows) == 0 || int64(offset) >= total {
				break
			}
		}
	}
	// A suspended account keeps its roles, and a notice can be emailed.
	open, err := postgres.Querier(ctx, s.deps.DB).Query(ctx, `SELECT u.id::text FROM workspace_members u
		WHERE u.tenant_id = $1::uuid AND u.id::text = ANY($2) AND u.deleted_at IS NULL AND `+identity.UsableAccountSQL("u")+` ORDER BY 1`,
		tenant.FromContext(ctx).TenantID, users)
	if err != nil {
		return nil, fmt.Errorf("list the accounts in use: %w", err)
	}
	return pgx.CollectRows(open, pgx.RowTo[string])
}

type datesText struct{ title, message string }

func notifyStaffDates(ctx context.Context, notes crud.Service, user, link string, text datesText) error {
	_, err := notes.Create(ctx, map[string]any{
		"auth_user_id": user, "type": StaffDatesNotification, "priority": "normal",
		"title": text.title, "message": text.message, "action_url": link,
	})
	if err != nil {
		return fmt.Errorf("notify %s of staff dates: %w", user, err)
	}
	return nil
}

func ownDatesText(dates []types.StaffDate) datesText {
	title := "A date of yours is coming up"
	if len(dates) > 1 {
		title = fmt.Sprintf("%d dates of yours are coming up", len(dates))
	}
	return datesText{title: title, message: joinDates(dates, func(d types.StaffDate) string {
		return "Your " + dateSentence(d)
	})}
}

func staffDatesText(dates []types.StaffDate) datesText {
	title := "A staff date is coming up"
	if len(dates) > 1 {
		title = fmt.Sprintf("%d staff dates are coming up", len(dates))
	}
	return datesText{title: title, message: joinDates(dates, func(d types.StaffDate) string {
		name := d.EmployeeName
		if name == "" {
			name = "An employee"
		}
		return name + ": " + dateSentence(d)
	})}
}

func joinDates(dates []types.StaffDate, line func(types.StaffDate) string) string {
	parts := make([]string, 0, datesNamed+1)
	for i, d := range dates {
		if i == datesNamed {
			parts = append(parts, fmt.Sprintf("And %d more.", len(dates)-datesNamed))
			break
		}
		parts = append(parts, line(d)+".")
	}
	return strings.Join(parts, " ")
}

// dateSentence says what happens and when: "work permit expires on 3 January 2027 (in 12 days)".
func dateSentence(d types.StaffDate) string {
	what, present, past := "", "ends", "ended"
	switch d.Kind {
	case types.StaffDateDocument:
		what, present, past = documentTypes[d.What], "expires", "expired"
		if what == "" {
			what = d.What
		}
	case types.StaffDateContract:
		what = "contract"
	case types.StaffDateProbation:
		what = "probation period"
	case types.StaffDateTraining:
		what, present, past = "training "+d.What, "expires", "expired"
	}
	day, err := time.Parse(time.DateOnly, d.DueOn)
	if err != nil {
		return what
	}
	date := day.Format("2 January 2006")
	switch {
	case d.DaysLeft < 0:
		return fmt.Sprintf("%s %s on %s", what, past, date)
	case d.DaysLeft == 0:
		return fmt.Sprintf("%s %s today", what, present)
	case d.DaysLeft == 1:
		return fmt.Sprintf("%s %s tomorrow", what, present)
	default:
		return fmt.Sprintf("%s %s on %s (in %d days)", what, present, date, d.DaysLeft)
	}
}

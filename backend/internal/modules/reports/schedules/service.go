package schedules

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functionreader"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service keeps the schedules and sends what is due.
type Service struct {
	deps   pluginkit.ServiceDeps
	authz  plugincaps.AuthorizationPort
	reader functionreader.Reader
}

// New returns the schedules over deps. registry is the host's function
// registry, asked for when a report is read: the functions of other modules
// are registered after this one is built.
func New(deps pluginkit.ServiceDeps, registry func() *functions.Registry) *Service {
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	s := &Service{
		deps: deps, authz: authz,
		reader: functionreader.Reader{Functions: registry, PluginEnabled: deps.PluginEnabled, Authz: authz}.WithDefaults(),
	}
	deps.Mail.Handle(mailKind, mailqueue.Handler{StillWanted: s.stillWanted})
	return s
}

// Choice is a report the caller may put on a schedule.
type Choice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Days is "span" when the report covers the chosen days, "as_of" when it
	// stands at the end of the last of them and "now" when it takes none.
	Days string `json:"days"`
}

// Listed is a schedule as its page shows it.
type Listed struct {
	Schedule
	// RunsAs is the person whose access the report is made with.
	RunsAs    string     `json:"runs_as"`
	NextRunAt *time.Time `json:"next_run_at,omitempty"`
	LastRun   *Run       `json:"last_run,omitempty"`
}

// Page is everything the schedules page needs.
type Page struct {
	Schedules []Listed `json:"schedules"`
	Reports   []Choice `json:"reports"`
	TimeZone  string   `json:"time_zone"`
	// EmailReady is false when the server has no email set up.
	EmailReady bool `json:"email_ready"`
}

// List returns the schedules the caller may see: those of reports they may
// read, and only their own when their role covers part of the company.
func (s *Service) List(ctx context.Context) (*Page, error) {
	out := &Page{
		Schedules: []Listed{}, Reports: []Choice{}, EmailReady: s.deps.Mail.Available(),
		TimeZone: companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID).String(),
	}
	readable := map[string]bool{}
	for _, k := range kinds {
		if s.reader.Check(ctx, k.function) == nil {
			readable[k.id] = true
			out.Reports = append(out.Reports, Choice{ID: k.id, Title: k.title(), Days: k.daysWord()})
		}
	}
	found, err := s.schedules(ctx, `ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	found = slices.DeleteFunc(found, func(v stored) bool { return !readable[v.Report] || !s.reaches(ctx, v) })
	if len(found) == 0 {
		return out, nil
	}
	last, err := s.lastRuns(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx, found)
	if err != nil {
		return nil, err
	}
	for _, v := range found {
		listed := Listed{Schedule: v.Schedule, RunsAs: names[v.runsAs], NextRunAt: v.nextRunAt}
		if run, ran := last[v.ID]; ran {
			listed.LastRun = &run
		}
		out.Schedules = append(out.Schedules, listed)
	}
	return out, nil
}

// shows reports whether the caller may see v and change it.
func (s *Service) shows(ctx context.Context, v stored) bool {
	k, ok := reportOf(v.Report)
	return ok && s.reader.Check(ctx, k.function) == nil && s.reaches(ctx, v)
}

func (s *Service) reaches(ctx context.Context, v stored) bool {
	return v.runsAs == tenant.FromContext(ctx).UserID || !plugincaps.SeesPartOfCompany(ctx, s.authz, "")
}

var errNoSchedule = apperr.NotFoundMsg("This schedule is no longer there.")

// find returns a schedule the caller may see.
func (s *Service) find(ctx context.Context, id string) (stored, error) {
	found, err := s.schedules(ctx, `AND id = $3`, strings.TrimSpace(id))
	if err != nil {
		return stored{}, err
	}
	if len(found) == 0 || !s.shows(ctx, found[0]) {
		return stored{}, errNoSchedule
	}
	return found[0], nil
}

func (s *Service) names(ctx context.Context, of []stored) (map[string]string, error) {
	ids := []string{}
	for _, v := range of {
		if !slices.Contains(ids, v.runsAs) {
			ids = append(ids, v.runsAs)
		}
	}
	rows, _, err := s.deps.CRUD.List(ctx, "User", map[string]any{
		"id": map[string]any{"$in": ids}, "__fields": []string{"id", "full_name"}, "__skip_total": true,
	}, int32(len(ids)), 0)
	if err != nil {
		return nil, fmt.Errorf("schedules: read who runs them: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[conv.AsString(row["id"])] = conv.AsString(row["full_name"])
	}
	return out, nil
}

// SaveRequest adds a schedule or changes one.
type SaveRequest struct {
	Schedule
	// New marks a schedule being added; ID is then an id the form made, so the
	// same form sent twice adds one schedule.
	New bool `json:"new"`
}

// Save stores the schedule, which from then on runs with the caller's access.
// The report is made once here, so a schedule its owner may not read, or that
// could not run, is refused while they are looking at it.
func (s *Service) Save(ctx context.Context, req SaveRequest) (*Listed, error) {
	v, err := req.check()
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(v.ID); err != nil {
		return nil, apperr.Validation("Open the form again and save it.")
	}
	existing, err := s.schedules(ctx, `AND id = $3`, v.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case len(existing) > 0 && !s.shows(ctx, existing[0]), len(existing) == 0 && !req.New:
		return nil, errNoSchedule
	case len(existing) > 0 && req.New:
		return s.listed(ctx, v.ID)
	}
	if k, _ := reportOf(v.Report); s.reader.Check(ctx, k.function) != nil {
		return nil, apperr.Forbidden("Your role does not let you read this report, so you cannot send it.")
	}
	if _, err := s.make(ctx, v, s.deps.Now(ctx)); err != nil {
		return nil, err
	}
	var next *time.Time
	if v.Active {
		at := v.next(s.deps.Now(ctx))
		next = &at
	}
	saved := &stored{Schedule: v, runsAs: tenant.FromContext(ctx).UserID, nextRunAt: next}
	if !req.New {
		if err := s.change(ctx, "update", &existing[0], saved, func(ctx context.Context) (bool, error) {
			return true, s.update(ctx, v, next)
		}); err != nil {
			return nil, err
		}
		return s.listed(ctx, v.ID)
	}
	all, err := s.schedules(ctx, ``)
	if err != nil {
		return nil, err
	}
	if len(all) >= maxSchedules {
		return nil, apperr.Validation(fmt.Sprintf("A company can keep %d schedules. Delete one you no longer need.", maxSchedules))
	}
	if err := s.change(ctx, "create", nil, saved, func(ctx context.Context) (bool, error) {
		return s.insert(ctx, v, next)
	}); err != nil {
		return nil, err
	}
	return s.listed(ctx, v.ID)
}

func (s *Service) listed(ctx context.Context, id string) (*Listed, error) {
	v, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	last, err := s.lastRuns(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx, []stored{v})
	if err != nil {
		return nil, err
	}
	out := &Listed{Schedule: v.Schedule, RunsAs: names[v.runsAs], NextRunAt: v.nextRunAt}
	if run, ran := last[v.ID]; ran {
		out.LastRun = &run
	}
	return out, nil
}

// ActiveRequest pauses a schedule or resumes it.
type ActiveRequest struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
}

// SetActive pauses a schedule or resumes it from its next time on: what fell
// due while it was paused is not sent.
func (s *Service) SetActive(ctx context.Context, req ActiveRequest) (*Listed, error) {
	v, err := s.find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if v.Active != req.Active {
		action, is := "pause", v
		is.Active, is.nextRunAt = req.Active, nil
		if req.Active {
			at := v.next(s.deps.Now(ctx))
			action, is.nextRunAt = "resume", &at
		}
		if err := s.change(ctx, action, &v, &is, func(ctx context.Context) (bool, error) {
			return true, s.setNext(ctx, v.ID, is.nextRunAt)
		}); err != nil {
			return nil, err
		}
	}
	return s.listed(ctx, v.ID)
}

// IDRequest names a schedule.
type IDRequest struct {
	ID string `json:"id"`
}

// Deleted confirms a deletion.
type Deleted struct {
	Deleted bool `json:"deleted"`
}

// Delete removes a schedule; an email of it that has not left is dropped.
func (s *Service) Delete(ctx context.Context, req IDRequest) (*Deleted, error) {
	v, err := s.find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if err := s.change(ctx, "delete", &v, nil, func(ctx context.Context) (bool, error) {
		return true, s.remove(ctx, v.ID)
	}); err != nil {
		return nil, err
	}
	return &Deleted{Deleted: true}, nil
}

// History is the latest runs of a schedule.
type History struct {
	Runs []Run `json:"runs"`
}

// Runs lists the latest runs of a schedule, newest first.
func (s *Service) Runs(ctx context.Context, req IDRequest) (*History, error) {
	v, err := s.find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	runs, err := s.runs(ctx, `SELECT `+runColumns+` FROM report_schedule_runs
		WHERE tenant_id = $1 AND company_id = $2 AND schedule_id = $3 ORDER BY created_at DESC, id LIMIT 20`, v.ID)
	if err != nil {
		return nil, err
	}
	return &History{Runs: runs}, nil
}

// SendRequest asks for a report now. RequestID is the form's own id for the
// press of the button.
type SendRequest struct {
	ID        string `json:"id"`
	RequestID string `json:"request_id"`
}

// askedPerHour bounds Send now, which writes to people outside the company.
const askedPerHour = 5

// generatingRunConflict returns 409 Conflict when a matching run key is still generating.
func generatingRunConflict(run *Run) error {
	if run != nil && run.Failed && run.Error == "generating" {
		return apperr.Conflict("this report is already being generated")
	}
	return nil
}

// SendNow makes the report for its recipients at once, with the access of the
// person the schedule runs as. The same request sent twice sends once.
func (s *Service) SendNow(ctx context.Context, req SendRequest) (*Run, error) {
	if _, err := uuid.Parse(strings.TrimSpace(req.RequestID)); err != nil {
		return nil, apperr.Validation("Press Send now again.")
	}
	v, err := s.find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if !s.deps.Mail.Available() {
		return nil, apperr.Validation(reasonNoEmail)
	}
	key := "asked:" + strings.TrimSpace(req.RequestID)
	if run, err := s.runByKey(ctx, v.ID, key); err != nil {
		return nil, err
	} else if run != nil {
		if err := generatingRunConflict(run); err != nil {
			return nil, err
		}
		return run, nil
	}
	now := s.deps.Now(ctx)
	// Reserve the hourly quota slot and claim the idempotency key BEFORE
	// running the expensive makeAsOwner report generation.
	var (
		held      stored
		reserved  string
		existed   bool
		scopeUser = tenant.FromContext(ctx).UserID
	)
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		found, err := s.schedules(ctx, `AND id = $3 FOR UPDATE`, v.ID)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errNoSchedule
		}
		held = found[0]
		scope := tenant.FromContext(ctx)
		rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT run_key FROM report_schedule_runs
			WHERE tenant_id = $1 AND schedule_id = $2 AND requested_by_id IS NOT NULL AND created_at > $3`,
			scope.TenantID, v.ID, now.Add(-time.Hour))
		if err != nil {
			return fmt.Errorf("schedules: count recent requests: %w", err)
		}
		recent, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("schedules: count recent requests: %w", err)
		}
		if slices.Contains(recent, key) {
			existed = true
			return nil
		}
		if len(recent) >= askedPerHour {
			return apperr.RateLimited("This report was sent several times in the last hour. Try again later.")
		}
		err = db.Querier(ctx, s.deps.DB).QueryRow(ctx, `INSERT INTO report_schedule_runs
				(tenant_id, company_id, schedule_id, run_key, due_at, failed, error, requested_by_id, created_at)
			VALUES ($1, $2, $3, $4, $5, true, 'generating', NULLIF($6, ''), $5)
			ON CONFLICT (tenant_id, schedule_id, run_key) DO NOTHING RETURNING id`,
			scope.TenantID, scope.CompanyID, v.ID, key, now, scopeUser).Scan(&reserved)
		if errors.Is(err, pgx.ErrNoRows) {
			existed = true
			return nil
		}
		if err != nil {
			return fmt.Errorf("schedules: reserve run: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if existed {
		run, err := s.runByKey(ctx, v.ID, key)
		if err != nil {
			return nil, err
		}
		if err := generatingRunConflict(run); err != nil {
			return nil, err
		}
		return run, nil
	}
	releaseSlot := func() {
		releaseCtx := context.WithoutCancel(ctx)
		scope := tenant.FromContext(releaseCtx)
		_, _ = db.Querier(releaseCtx, s.deps.DB).Exec(releaseCtx, `DELETE FROM report_schedule_runs
			WHERE tenant_id = $1 AND schedule_id = $2 AND id = $3 AND run_key = $4 AND error = 'generating'`,
			scope.TenantID, v.ID, reserved, key)
	}
	report, err := s.makeAsOwner(ctx, held, now)
	if err != nil {
		releaseSlot()
		if reason, final := s.reason(ctx, held, err); final {
			return nil, apperr.Validation(reason)
		}
		return nil, err
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		scope := tenant.FromContext(ctx)
		var from, to *time.Time
		if k, _ := reportOf(held.Report); k.dated() {
			from, to = &report.from, &report.to
		}
		tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE report_schedule_runs
			SET date_from = $4, date_to = $5, failed = false, error = ''
			WHERE tenant_id = $1 AND schedule_id = $2 AND id = $3`,
			scope.TenantID, v.ID, reserved, from, to)
		if err != nil {
			return fmt.Errorf("schedules: finalize run: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errNoSchedule
		}
		if err := s.queue(ctx, held, reserved, outcome{key: key, due: now, report: report, askedFor: scopeUser}); err != nil {
			return err
		}
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `DELETE FROM report_schedule_runs
			WHERE tenant_id = $1 AND schedule_id = $2 AND created_at < $3`, scope.TenantID, v.ID, s.deps.Now(ctx).Add(-keepRuns)); err != nil {
			return fmt.Errorf("schedules: drop old runs: %w", err)
		}
		return nil
	})
	if err != nil {
		releaseSlot()
		return nil, err
	}
	return s.runByKey(ctx, v.ID, key)
}

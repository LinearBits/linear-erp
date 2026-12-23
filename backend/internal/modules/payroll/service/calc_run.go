package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TaxBracket defines a progressive tax band: incomes up to UpTo are taxed at Rate.
type TaxBracket struct {
	UpTo float64
	Rate float64
}

// computeBracketTax calculates progressive tax for the given gross income.
func computeBracketTax(gross float64, brackets []TaxBracket) float64 {
	if gross <= 0 || len(brackets) == 0 {
		return 0
	}
	var tax float64
	prev := 0.0
	for _, b := range brackets {
		if gross <= prev {
			break
		}
		taxable := math.Min(gross, b.UpTo) - prev
		tax += taxable * b.Rate
		prev = b.UpTo
	}
	if tax < 0 {
		return 0
	}
	return tax
}

func (s *Service) ProcessPayroll(
	ctx context.Context,
	req types.ProcessPayrollRequest,
) (*types.ProcessPayrollResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.ProcessPayroll")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ProcessPayroll")

	scope := tenant.FromContext(ctx)

	companyID := strings.TrimSpace(req.CompanyID)
	if companyID == "" {
		companyID = scope.CompanyID
	} else if scope.CompanyID != "" && companyID != scope.CompanyID {
		return nil, apperr.Forbidden("not authorized to process payroll for the requested company")
	}
	if companyID == "" {
		return nil, apperr.BadRequest("company_id is required")
	}
	if strings.TrimSpace(req.PeriodStart) == "" || strings.TrimSpace(req.PeriodEnd) == "" {
		return nil, apperr.BadRequest("period_start and period_end are required")
	}
	period, err := parsePayrollPeriod(req.PeriodStart, req.PeriodEnd)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	if err := normalizeRunType(&req); err != nil {
		return nil, err
	}
	req.PeriodStart = period.start.Format("2006-01-02")
	req.PeriodEnd = period.end.Format("2006-01-02")
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return nil, err
	}
	if settings.EnforcePayPeriod && req.RunType == types.RunTypeRegular {
		if err := s.refuseOffPeriodRun(ctx, scope.TenantID, companyID, period); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(req.PayDate) == "" {
		// The company's default pay day (Settings > HR & payroll), the
		// period's last day unless it chose a day of the month. A run outside
		// the regular payroll is paid when it is made.
		payDate := settings.PayDate(period.end)
		if req.RunType != types.RunTypeRegular {
			payDate = companyday.Today(ctx, s.deps.CRUD, companyID, time.Now())
		}
		req.PayDate = payDate.Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.PayDate)); err != nil {
		return nil, apperr.Validation("pay_date must be a YYYY-MM-DD date")
	}
	req.PayDate = strings.TrimSpace(req.PayDate)
	startedBy := strings.TrimSpace(scope.UserID)
	if startedBy == "" {
		return nil, apperr.Forbidden("running payroll requires a signed-in user")
	}

	tenantID := strings.TrimSpace(req.TenantID)
	if tenantID == "" {
		tenantID = scope.TenantID
	} else if scope.TenantID != "" && tenantID != scope.TenantID {
		return nil, apperr.Forbidden("not authorized to process payroll for the requested tenant")
	}

	// Payroll is kept in the company's base currency: the ledger's.
	currency, err := s.companyCurrency(ctx, companyID)
	if err != nil {
		return nil, err
	}
	if currency == "" {
		return nil, apperr.Validation("the company has no base currency")
	}
	runNumber := strings.TrimSpace(req.RunNumber)
	autoNumber := runNumber == ""
	if autoNumber {
		ps := strings.TrimSpace(req.PeriodStart)
		runNumber = fmt.Sprintf("%s-%s", runNumberPrefixes[req.RunType], ps[:min(7, len(ps))])
	}

	runData := map[string]any{
		"id":                uuid.New().String(),
		"company_id":        companyID,
		"tenant_id":         tenantID,
		"run_number":        runNumber,
		"run_type":          req.RunType,
		"pays_hourly_leave": true,
		"period_start":      req.PeriodStart,
		"period_end":        req.PeriodEnd,
		"pay_date":          req.PayDate,
		"accrual_date":      accrualDate(req.PayDate, period),
		"status":            "processing",
		"created_by_id":     startedBy,
		"currency":          currency,
		"total_gross":       0,
		"total_deductions":  0,
		"total_tax":         0,
		"total_net":         0,
		"employee_count":    0,
	}

	var runID string
	var created events.Event
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		crudPort := s.deps.CRUD
		// Serialize run creation per company so two concurrent requests
		// cannot both pass the overlap check below.
		if err := payrollCompanyLock(txCtx, tenantID, companyID); err != nil {
			return err
		}
		if autoNumber {
			// A failed run keeps its number (the unique index only frees
			// cancelled runs); re-running the period gets the next suffix.
			if runNumber, err = nextFreePayrollRunNumber(txCtx, crudPort, tenantID, companyID, runNumber); err != nil {
				return err
			}
			runData["run_number"] = runNumber
		}
		if err := s.rejectOverlappingPayrollRun(txCtx, crudPort, tenantID, companyID, runNumber, req.RunType, period); err != nil {
			return err
		}
		if err := checkPayrollChronology(txCtx, crudPort, tenantID, companyID, runPlace{period: period}, true); err != nil {
			return err
		}

		runRecord, err := crudPort.Create(txCtx, "PayrollRun", runData)
		if err != nil {
			return err
		}
		runID = mapString(runRecord, "id")
		if runID == "" {
			return fmt.Errorf("payroll run create returned no id")
		}

		// payroll_run.created is a notification (workflow triggers, webhooks);
		// the calculation runs below, in this request.
		payload := map[string]any{
			"period_start": req.PeriodStart,
			"period_end":   req.PeriodEnd,
			"pay_date":     req.PayDate,
			"currency":     currency,
			"run_number":   runNumber,
			"run_type":     req.RunType,
		}
		created = events.Event{
			Type:      events.PayrollRunCreated,
			TenantID:  tenantID,
			CompanyID: companyID,
			EntityID:  runID,
			Payload:   payload,
		}

		return s.deps.Outbox.Enqueue(txCtx, created)
	})

	if err != nil {
		return nil, err
	}

	// Calculate in this request, not in an event subscriber: a large payroll
	// does not fit the event handler time limit. A failure is recorded on the
	// run ("error") so it can be cancelled and re-run.
	runRef := payrollRunRef{
		id: runID, tenantID: tenantID, companyID: companyID,
		periodStart: req.PeriodStart, periodEnd: req.PeriodEnd, currency: currency,
		runType: req.RunType, employeeIDs: req.EmployeeIDs,
	}
	if err := s.calculatePayrollRun(ctx, runRef); err != nil {
		// A missing tax band or salary is the shop's to fix, and the run says so.
		level := slog.LevelError
		if apperr.IsClientStatus(err) {
			level = slog.LevelWarn
		}
		logging.InfraEvent(ctx, level, "payroll.calculation_failed", logging.ErrorAttr(err))
		if writeErr := s.failPayrollRun(ctx, runRef, err); writeErr != nil {
			return nil, apperr.Internal("could not record the failure of payroll run "+runID, errors.Join(err, writeErr))
		}
	}
	status := "error"
	run, err := s.deps.CRUD.Get(ctx, "PayrollRun", runID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "payroll.run_status_reload_failed",
			logging.ErrorAttr(err),
			slog.String("payroll_run_id", runID),
			slog.String(logging.FieldFailureLocation, "payroll.service.ProcessPayroll"),
			slog.String(logging.FieldFailureStep, "reload_run_status"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)
	} else if run != nil {
		status = mapString(run, "status")
	}

	return &types.ProcessPayrollResponse{
		PayrollRunID: runID,
		RunNumber:    runNumber,
		Status:       status,
	}, nil
}

// rejectOverlappingPayrollRun refuses a regular run whose period overlaps a
// live regular run of the same company, and any run that reuses a run number;
// cancelled and failed runs do not count. Legitimate weekly/bi-weekly runs
// never overlap. Off-cycle and final runs fall inside a regular period.
func (s *Service) rejectOverlappingPayrollRun(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID, runNumber, runType string,
	period payrollPeriod,
) error {
	filters := map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"period_start": map[string]any{"$lte": period.end.Format("2006-01-02")},
		"period_end":   map[string]any{"$gte": period.start.Format("2006-01-02")},
		"__skip_total": true,
	}
	const pageSize int32 = 100
	for offset := int32(0); runType == types.RunTypeRegular; offset += pageSize {
		rows, _, err := crudPort.List(ctx, "PayrollRun", filters, pageSize, offset)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if payrollRunIsDead(r) || runTypeOf(r) != types.RunTypeRegular {
				continue
			}
			start, okStart := mapDate(r, "period_start")
			end, okEnd := mapDate(r, "period_end")
			if okStart && okEnd && (end.Before(period.start) || start.After(period.end)) {
				continue
			}
			return apperr.Conflict("a payroll run already covers part of this period: " + mapString(r, "run_number"))
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	sameNumber, _, err := crudPort.List(ctx, "PayrollRun", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"run_number": runNumber,
	}, 50, 0)
	if err != nil {
		return err
	}
	for _, r := range sameNumber {
		if mapString(r, "run_number") == runNumber && !strings.EqualFold(strings.TrimSpace(mapString(r, "status")), "cancelled") {
			return apperr.Conflict("payroll run number " + runNumber + " is already in use")
		}
	}
	return nil
}

// nextFreePayrollRunNumber returns base, or base-2, base-3… when base is held
// by a run that is not cancelled (uq_payroll_run_company_period).
func nextFreePayrollRunNumber(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, base string) (string, error) {
	for n := 1; n <= 100; n++ {
		candidate := base
		if n > 1 {
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		rows, _, err := crudPort.List(ctx, "PayrollRun", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "run_number": candidate,
		}, 50, 0)
		if err != nil {
			return "", err
		}
		taken := false
		for _, r := range rows {
			if mapString(r, "run_number") == candidate && !strings.EqualFold(strings.TrimSpace(mapString(r, "status")), "cancelled") {
				taken = true
				break
			}
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", apperr.Conflict("no free payroll run number for " + base + "; pass run_number")
}

func payrollRunIsDead(run map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(mapString(run, "status"))) {
	case "cancelled", "error":
		return true
	}
	return false
}

func (s *Service) companyCurrency(ctx context.Context, companyID string) (string, error) {
	crudPort := s.deps.CRUD
	company, err := crudPort.Get(ctx, "Company", companyID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return "", nil
		}
		logging.InfraEvent(ctx, slog.LevelWarn, "payroll.company_currency_lookup_failed",
			logging.ErrorAttr(err),
			slog.String("company_id", companyID),
			slog.String(logging.FieldFailureLocation, "payroll.service.companyCurrency"),
			slog.String(logging.FieldFailureStep, "get_company"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)
		return "", err
	}
	if company == nil {
		return "", nil
	}
	return strings.ToUpper(strings.TrimSpace(mapString(company, "currency"))), nil
}

type payrollTotals struct {
	gross            float64
	deductions       float64
	tax              float64
	net              float64
	employerBenefits float64

	employerContributions float64
}

// payrollDate is a stored date column as YYYY-MM-DD ("" when unset).
func payrollDate(row map[string]any, key string) string {
	if d, ok := mapDate(row, key); ok {
		return d.Format("2006-01-02")
	}
	return ""
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

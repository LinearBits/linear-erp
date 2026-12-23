package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/reportdoc"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scheduledReportRunner sends the one report the server settings ask for
// (SCHEDULED_REPORTS_*). Companies set up their own in reports/schedules.
type scheduledReportRunner struct {
	reports       plugincaps.ReportsGenerationPort
	emailSvc      *platformemail.Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	// companies reads the company's time zone: the report covers the
	// company's last 30 calendar days, not UTC's.
	companies companyday.CompanyReader
}

func (r *scheduledReportRunner) Run(ctx context.Context, cfg jobs.ScheduledReportsConfig) error {
	if cfg.TenantID != "" && !pluginkit.CompanyHasApps(ctx, r.pluginEnabled, cfg.TenantID, cfg.CompanyID, "reports") {
		return nil
	}
	scope := tenant.Scope{
		TenantID:  cfg.TenantID,
		CompanyID: cfg.CompanyID,
		UserID:    "scheduled-report",
		Role:      "tenant_admin",
	}
	ctx = tenant.WithScope(ctx, scope)
	dateTo := companyday.Today(ctx, r.companies, cfg.CompanyID, time.Now())
	dateFrom := dateTo.AddDate(0, 0, -30)
	var data any
	var err error
	reportType := cfg.ReportType
	switch reportType {
	case "trial_balance", "balance_sheet", "profit_loss", "cash_flow":
		var resp *plugincaps.FinancialStatementResponse
		resp, err = r.reports.GenerateStatement(ctx, plugincaps.FinancialStatementRequest{
			CompanyID:   cfg.CompanyID,
			PeriodStart: dateFrom,
			PeriodEnd:   dateTo,
			ReportType:  reportType,
		})
		if resp != nil {
			data = resp.Data
		}
	case "ar_aging", "ap_aging":
		var resp *plugincaps.AgingReportResponse
		resp, err = r.reports.GenerateAgingReport(ctx, plugincaps.AgingReportRequest{
			CompanyID:  cfg.CompanyID,
			AsOfDate:   dateTo,
			ReportType: reportType,
		})
		if resp != nil {
			data = reportdoc.AgingData{Report: resp.Data}
		}
	case "inventory_valuation":
		var resp *plugincaps.InventoryValuationResponse
		resp, err = r.reports.GenerateInventoryValuation(ctx, plugincaps.InventoryValuationRequest{
			CompanyID: cfg.CompanyID,
			AsOfDate:  dateTo,
		})
		if resp != nil {
			figures := map[string]any{"total_value": resp.TotalValue}
			maps.Copy(figures, resp.Data)
			data = figures
		}
	case "transaction_report":
		var resp *plugincaps.TransactionReportResponse
		resp, err = r.reports.GenerateTransactionReport(ctx, plugincaps.TransactionReportRequest{
			CompanyID:   cfg.CompanyID,
			PeriodStart: dateFrom,
			PeriodEnd:   dateTo,
		})
		if resp != nil {
			data = map[string]any{"rows": resp.Transactions, "incomplete": resp.Incomplete}
		}
	default:
		err = fmt.Errorf("unknown scheduled report type %q", reportType)
	}
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "jobs.scheduled_report.generate_failed",
			logging.ErrorAttr(err),
			slog.String("report_type", cfg.ReportType),
			slog.String(logging.FieldFailureLocation, "app.scheduledReportRunner.Run"),
			slog.String(logging.FieldFailureStep, "generate_report"),
		)
		return fmt.Errorf("generate report %s: %w", cfg.ReportType, err)
	}
	mail, err := r.write(ctx, cfg, dateFrom, dateTo, data)
	if err != nil {
		return fmt.Errorf("write report %s: %w", cfg.ReportType, err)
	}
	if len(cfg.Recipients) > 0 && (r.emailSvc == nil || !r.emailSvc.Available()) {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"jobs.scheduled_report.email_not_configured",
			"jobs.reports",
			"send_email",
			errors.New("outbound email is not configured for scheduled reports"),
		)
	}
	// One address that cannot be reached must not cost the others their copy.
	var sendErrs []error
	for _, to := range cfg.Recipients {
		to = strings.TrimSpace(to)
		if to == "" {
			continue
		}
		mail.To = []string{to}
		if _, err := r.emailSvc.SendMessage(ctx, mail); err != nil {
			sendErrs = append(sendErrs, logging.LogInfraErrorAndReturn(
				ctx,
				"jobs.scheduled_report.send_failed",
				"jobs.reports",
				"send_email",
				err,
			))
		}
	}
	return errors.Join(sendErrs...)
}

// write lays the report out as an email with its tables as CSV files.
func (r *scheduledReportRunner) write(ctx context.Context, cfg jobs.ScheduledReportsConfig, from, to time.Time, data any) (platformemail.Message, error) {
	var name, currency string
	loc := time.UTC
	if cfg.CompanyID != "" {
		company, err := r.companies.Get(ctx, "Company", cfg.CompanyID)
		if err != nil {
			return platformemail.Message{}, err
		}
		name, currency = conv.AsString(company["name"]), conv.AsString(company["currency"])
		loc = companyday.LocationNamed(conv.AsString(company["timezone"]))
	}
	doc, err := reportdoc.Build(cfg.ReportType, data, reportdoc.Options{From: from, To: to, At: time.Now().In(loc), Currency: currency})
	if err != nil {
		return platformemail.Message{}, err
	}
	files, err := doc.Files(strings.TrimSpace(name + " " + doc.Title + " " + to.Format(time.DateOnly)))
	if err != nil {
		return platformemail.Message{}, err
	}
	html, text, err := doc.Mail(name).Render()
	if err != nil {
		return platformemail.Message{}, err
	}
	return platformemail.Message{Subject: "Scheduled report: " + doc.Title + ", " + doc.Period, HTML: html, Text: text, Attachments: files}, nil
}

package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// taxReportTypes are the returns the tax summary computes: output tax on
// sales and invoices less input tax on bills.
var taxReportTypes = map[string]bool{"vat_return": true, "sales_tax": true}

// GenerateTaxReportRequest asks for a tax return over a period (YYYY-MM-DD).
type GenerateTaxReportRequest struct {
	ReportType  string `json:"report_type"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
}

// TaxReportRequest names a tax return (submitTaxReport, approveTaxReport).
type TaxReportRequest struct {
	ID string `json:"id"`
}

// GenerateTaxReport computes a tax return for a period from the ledger (the
// tax summary) and saves it as a draft TaxReport; generating again replaces a
// draft's figures. A period already submitted or approved is not generated
// again. The figures are never typed in.
func (s *DefaultReportService) GenerateTaxReport(ctx context.Context, req GenerateTaxReportRequest) (map[string]any, error) {
	reportType := strings.TrimSpace(req.ReportType)
	if !taxReportTypes[reportType] {
		return nil, apperr.Validation("report_type must be vat_return or sales_tax")
	}
	start, err := time.Parse("2006-01-02", strings.TrimSpace(req.PeriodStart))
	if err != nil {
		return nil, apperr.Validation("period_start must be a YYYY-MM-DD date")
	}
	end, err := time.Parse("2006-01-02", strings.TrimSpace(req.PeriodEnd))
	if err != nil || end.Before(start) {
		return nil, apperr.Validation("period_end must be a YYYY-MM-DD date on or after period_start")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	from, to := start.Format("2006-01-02"), end.Format("2006-01-02")
	var out map[string]any
	err = s.deps.TxMgr.WithSerializableTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.repo.ListForUpdate(txCtx, "TaxReport", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "report_type": reportType,
			"period_start": map[string]any{"$gte": from, "$lt": start.AddDate(0, 0, 1).Format(time.DateOnly)},
			"period_end":   map[string]any{"$gte": to, "$lt": end.AddDate(0, 0, 1).Format(time.DateOnly)},
			"deleted_at":   nil, "__skip_total": true,
		}, 2, 0)
		if err != nil {
			return fmt.Errorf("list tax reports: %w", err)
		}
		if len(rows) > 1 {
			return apperr.Conflict(fmt.Sprintf("more than one %s report exists for %s to %s", reportType, from, to))
		}
		if len(rows) == 1 {
			if status := strings.ToLower(crud.Stringify(rows[0]["status"])); status != "draft" {
				return apperr.Conflict(fmt.Sprintf("the %s for %s to %s is already %s", reportType, from, to, status))
			}
		}
		summary, err := s.GetTaxSummary(txCtx, types.ReportRequest{TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, DateFrom: from, DateTo: to})
		if err != nil {
			return err
		}
		figures := map[string]any{
			"total_sales":     summary.TotalRevenue,
			"taxable_sales":   summary.TaxableSales,
			"tax_collected":   summary.OutputTaxCollected,
			"total_purchases": money.Round(summary.TaxablePurchases+summary.ExemptPurchases, money.MaxDecimals),
			"tax_paid":        summary.InputTaxPaid,
			"net_tax":         summary.NetTaxLiability,
		}
		if len(rows) == 1 {
			out, err = s.repo.Update(txCtx, "TaxReport", crud.Stringify(rows[0]["id"]), figures)
			return err
		}
		reportCode := fmt.Sprintf("%s-%s", strings.ToUpper(reportType), start.Format("2006-01"))
		if endDay, err := time.Parse(time.DateOnly, to); err == nil && endDay.Format("2006-01") != start.Format("2006-01") {
			reportCode = fmt.Sprintf("%s-%s_%s", strings.ToUpper(reportType), start.Format("2006-01"), endDay.Format("2006-01"))
		}
		record := map[string]any{
			"id": uuid.NewString(), "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			"report_type": reportType, "report_code": reportCode,
			"period_start": from, "period_end": to, "status": "draft",
		}
		for k, v := range figures {
			record[k] = v
		}
		out, err = s.repo.Create(txCtx, "TaxReport", record)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SubmitTaxReport marks a draft return as filed; its figures are final.
func (s *DefaultReportService) SubmitTaxReport(ctx context.Context, req TaxReportRequest) (map[string]any, error) {
	return s.moveTaxReport(ctx, req.ID, "draft", "submitted")
}

// ApproveTaxReport records that a filed return was accepted.
func (s *DefaultReportService) ApproveTaxReport(ctx context.Context, req TaxReportRequest) (map[string]any, error) {
	return s.moveTaxReport(ctx, req.ID, "submitted", "approved")
}

func (s *DefaultReportService) moveTaxReport(ctx context.Context, id, from, to string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withTx(ctx, func(txCtx context.Context) error {
		rows, _, err := s.repo.ListForUpdate(txCtx, "TaxReport", map[string]any{
			"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("TaxReport", id)
		}
		if status := strings.ToLower(crud.Stringify(rows[0]["status"])); status != from {
			return apperr.Conflict(fmt.Sprintf("only a %s tax report can become %s (it is %s)", from, to, status))
		}
		out, err = s.repo.Update(txCtx, "TaxReport", id, map[string]any{"status": to})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// withTx runs fn in a transaction.
func (s *DefaultReportService) withTx(ctx context.Context, fn func(context.Context) error) error {
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error { return fn(txCtx) })
}

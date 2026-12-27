package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/taxreturn"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// taxReportTypes are the returns the ledger computes: output tax on sales and
// invoices less input tax on bills, and the tax deducted from supplier payments.
var taxReportTypes = map[string]bool{"vat_return": true, "sales_tax": true, taxreturn.Withholding: true}

// GenerateTaxReportRequest asks for a tax return over a period (YYYY-MM-DD).
type GenerateTaxReportRequest struct {
	ReportType  string `json:"report_type"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
	// DueDate is the day the tax authority wants the return paid, optional.
	// Left out when a draft is generated again, the draft keeps its own.
	DueDate string `json:"due_date"`
}

// GenerateTaxReport computes a tax return for a period from the ledger (the
// tax summary) and saves it as a draft TaxReport; generating again replaces a
// draft's figures. A period already submitted or approved is not generated
// again. The figures are never typed in. What the return declares is the
// period's own tax plus the tax posted into earlier filed periods since they
// were filed (see earlierPeriodAdjustments). Finance files, settles and pays
// the return (submitTaxReport, payTaxReturn).
func (s *DefaultReportService) GenerateTaxReport(ctx context.Context, req GenerateTaxReportRequest) (map[string]any, error) {
	reportType := strings.TrimSpace(req.ReportType)
	if !taxReportTypes[reportType] {
		return nil, apperr.Validation("report_type must be vat_return, sales_tax or withholding")
	}
	start, err := time.Parse("2006-01-02", strings.TrimSpace(req.PeriodStart))
	if err != nil {
		return nil, apperr.Validation("period_start must be a YYYY-MM-DD date")
	}
	end, err := time.Parse("2006-01-02", strings.TrimSpace(req.PeriodEnd))
	if err != nil || end.Before(start) {
		return nil, apperr.Validation("period_end must be a YYYY-MM-DD date on or after period_start")
	}
	dueDate := strings.TrimSpace(req.DueDate)
	if dueDate != "" {
		due, err := time.Parse(time.DateOnly, dueDate)
		if err != nil || due.Before(end) {
			return nil, apperr.Validation("due_date must be a YYYY-MM-DD date on or after period_end")
		}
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
		figures, err := s.taxReturnFigures(txCtx, resolved, reportType, start, end)
		if err != nil {
			return err
		}
		if dueDate != "" {
			figures["due_date"] = dueDate
		}
		if len(rows) == 1 {
			id := crud.Stringify(rows[0]["id"])
			if out, err = s.repo.Update(txCtx, "TaxReport", id, figures); err != nil {
				return err
			}
			return crud.PublishUpdated(txCtx, "TaxReport", id, rows[0], out)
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
		if out, err = s.repo.Create(txCtx, "TaxReport", record); err != nil {
			return err
		}
		return crud.PublishCreated(txCtx, "TaxReport", crud.Stringify(out["id"]), out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// taxReturnFigures are what a return declares, read from the ledger.
func (s *DefaultReportService) taxReturnFigures(ctx context.Context, resolved tenant.ResolvedScope, reportType string, start, end time.Time) (map[string]any, error) {
	from, to := start.Format(time.DateOnly), end.Format(time.DateOnly)
	if reportType == taxreturn.Withholding {
		return s.withholdingFigures(ctx, resolved, start, end)
	}
	summary, err := s.GetTaxSummary(ctx, types.ReportRequest{TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, DateFrom: from, DateTo: to})
	if err != nil {
		return nil, err
	}
	decimals, err := s.companyDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	adjustOutput, adjustInput, err := s.earlierPeriodAdjustments(ctx, resolved, start, decimals)
	if err != nil {
		return nil, err
	}
	outputDue := money.Round(summary.OutputTaxCollected+adjustOutput, decimals)
	inputDue := money.Round(summary.InputTaxPaid+adjustInput, decimals)
	return map[string]any{
		"total_sales":     summary.TotalRevenue,
		"taxable_sales":   summary.TaxableSales,
		"tax_collected":   summary.OutputTaxCollected,
		"total_purchases": money.Round(summary.TaxablePurchases+summary.ExemptPurchases, money.MaxDecimals),
		"tax_paid":        summary.InputTaxPaid,
		"net_tax":         summary.NetTaxLiability,

		"adjustment_output_tax": adjustOutput,
		"adjustment_input_tax":  adjustInput,
		"output_tax_due":        outputDue,
		"input_tax_due":         inputDue,
		"amount_due":            money.Round(outputDue-inputDue, decimals),
	}, nil
}

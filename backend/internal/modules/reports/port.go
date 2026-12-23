package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// reportsGenerationPort adapts the internal ReportService to the neutral
// plugincaps.ReportsGenerationPort contract so other modules can consume
// reports without importing this package.
type reportsGenerationPort struct {
	svc service.ReportService
}

// NewReportsGenerationPort wraps svc as a plugincaps.ReportsGenerationPort.
func NewReportsGenerationPort(svc service.ReportService) plugincaps.ReportsGenerationPort {
	return &reportsGenerationPort{svc: svc}
}

func toReq(companyID string, start, end time.Time) types.ReportRequest {
	return types.ReportRequest{
		CompanyID: companyID,
		DateFrom:  start.Format(time.DateOnly),
		DateTo:    end.Format(time.DateOnly),
	}
}

func (p *reportsGenerationPort) GenerateStatement(
	ctx context.Context,
	req plugincaps.FinancialStatementRequest,
) (*plugincaps.FinancialStatementResponse, error) {
	r := toReq(req.CompanyID, req.PeriodStart, req.PeriodEnd)
	var statement any
	var err error
	switch req.ReportType {
	case "trial_balance":
		statement, err = p.svc.GetTrialBalance(ctx, r)
	case "balance_sheet":
		statement, err = p.svc.GetBalanceSheet(ctx, r)
	case "profit_loss":
		statement, err = p.svc.GetProfitLoss(ctx, r)
	case "cash_flow":
		statement, err = p.svc.GetCashFlow(ctx, r)
	default:
		return nil, fmt.Errorf("reports: unknown report_type %q", req.ReportType)
	}
	if err != nil {
		return nil, err
	}
	data, err := statementData(statement)
	if err != nil {
		return nil, err
	}
	return &plugincaps.FinancialStatementResponse{
		ReportType:  req.ReportType,
		CompanyID:   req.CompanyID,
		PeriodStart: req.PeriodStart,
		PeriodEnd:   req.PeriodEnd,
		Data:        data,
		GeneratedAt: time.Now(),
	}, nil
}

// statementData is the statement as its JSON document, the shape the
// statement endpoints return.
func statementData(statement any) (map[string]any, error) {
	raw, err := json.Marshal(statement)
	if err != nil {
		return nil, fmt.Errorf("reports: encode statement: %w", err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("reports: decode statement: %w", err)
	}
	return data, nil
}

func (p *reportsGenerationPort) GenerateAgingReport(
	ctx context.Context,
	req plugincaps.AgingReportRequest,
) (*plugincaps.AgingReportResponse, error) {
	r := toReq(req.CompanyID, req.AsOfDate, req.AsOfDate)
	var resp *types.AgingReportResponse
	var err error
	switch req.ReportType {
	case "ar_aging":
		resp, err = p.svc.GetARAgingReport(ctx, r)
	case "ap_aging":
		resp, err = p.svc.GetAPAgingReport(ctx, r)
	default:
		return nil, fmt.Errorf("reports: unknown aging report_type %q", req.ReportType)
	}
	if err != nil {
		return nil, err
	}
	return &plugincaps.AgingReportResponse{
		ReportType:  req.ReportType,
		CompanyID:   req.CompanyID,
		AsOfDate:    req.AsOfDate,
		Data:        map[string]any{"buckets": resp.Buckets, "bucket_order": resp.BucketOrder, "total_outstanding": resp.TotalOutstanding},
		GeneratedAt: time.Now(),
	}, nil
}

func (p *reportsGenerationPort) GenerateInventoryValuation(
	ctx context.Context,
	req plugincaps.InventoryValuationRequest,
) (*plugincaps.InventoryValuationResponse, error) {
	r := toReq(req.CompanyID, req.AsOfDate, req.AsOfDate)
	resp, err := p.svc.GetInventoryValuation(ctx, r)
	if err != nil {
		return nil, err
	}
	return &plugincaps.InventoryValuationResponse{
		CompanyID: req.CompanyID,
		AsOfDate:  req.AsOfDate,
		Method:    req.ValuationMethod,
		Data: map[string]any{
			"rows": resp.Rows, "negative_stock_rows": resp.NegativeStockRows, "unknown_cost_rows": resp.UnknownCostRows, "incomplete": resp.Incomplete,
		},
		TotalValue:  resp.TotalValue,
		GeneratedAt: time.Now(),
	}, nil
}

func (p *reportsGenerationPort) GenerateTransactionReport(
	ctx context.Context,
	req plugincaps.TransactionReportRequest,
) (*plugincaps.TransactionReportResponse, error) {
	r := toReq(req.CompanyID, req.PeriodStart, req.PeriodEnd)
	resp, err := p.svc.GetTransactionReport(ctx, r)
	if err != nil {
		return nil, err
	}
	return &plugincaps.TransactionReportResponse{
		CompanyID:    req.CompanyID,
		AccountID:    req.AccountID,
		PeriodStart:  req.PeriodStart,
		PeriodEnd:    req.PeriodEnd,
		Transactions: resp.Rows,
		RowCount:     len(resp.Rows),
		Incomplete:   resp.Incomplete,
		GeneratedAt:  time.Now(),
	}, nil
}

// compile-time interface check
var _ plugincaps.ReportsGenerationPort = (*reportsGenerationPort)(nil)

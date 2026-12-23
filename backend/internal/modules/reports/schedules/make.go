package schedules

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/reportdoc"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// kind is a report that can go by email: the function its page reads, so the
// email shows what the page shows, to whoever the page would show it to.
type kind struct {
	id       string
	function string
	// openItems names the side whose open items split an aging report per
	// customer or supplier.
	openItems string
}

const openItemsFunction = "getOpenItems"

var kinds = []kind{
	{id: reportdoc.Sales, function: "getSalesAnalytics"},
	{id: reportdoc.ProfitLoss, function: "getProfitLoss"},
	{id: reportdoc.BalanceSheet, function: "getBalanceSheet"},
	{id: reportdoc.CashFlow, function: "getCashFlow"},
	{id: reportdoc.TrialBalance, function: "getTrialBalance"},
	{id: reportdoc.ReceivablesAging, function: "getARAgingReport", openItems: "receivable"},
	{id: reportdoc.PayablesAging, function: "getAPAgingReport", openItems: "payable"},
	{id: reportdoc.TaxSummary, function: "getTaxSummary"},
	{id: reportdoc.Transactions, function: "getTransactionReport"},
	{id: reportdoc.LowStock, function: "getLowStockItems"},
	{id: reportdoc.InventoryValuation, function: "getInventoryValuation"},
}

func reportOf(id string) (kind, bool) {
	for _, k := range kinds {
		if k.id == id {
			return k, true
		}
	}
	return kind{}, false
}

func (k kind) title() string { return reportdoc.Title(k.id) }

// lowStockRows is how many low items one report lists (the function's cap).
const lowStockRows = 500

func (k kind) payload(from, to time.Time) map[string]any {
	first, last := from.Format(time.DateOnly), to.Format(time.DateOnly)
	switch {
	case k.id == reportdoc.LowStock:
		return map[string]any{"limit": lowStockRows}
	case reportdoc.DaysOf(k.id) == reportdoc.Live:
		return map[string]any{}
	case reportdoc.DaysOf(k.id) == reportdoc.AsOf:
		return map[string]any{"date_to": last}
	default:
		return map[string]any{"date_from": first, "date_to": last}
	}
}

// made is a report ready to be sent.
type made struct {
	company  mailqueue.Company
	from, to time.Time
	doc      reportdoc.Document
	files    []email.Attachment
}

// dated reports whether the report covers days, rather than this moment.
func (k kind) dated() bool { return reportdoc.DaysOf(k.id) != reportdoc.Live }

// make reads the report as the user in ctx, for a run due at due. An error the
// user's access or the request causes is a client error.
func (s *Service) make(ctx context.Context, schedule Schedule, due time.Time) (*made, error) {
	k, ok := reportOf(schedule.Report)
	if !ok {
		return nil, fmt.Errorf("schedules: unknown report %q", schedule.Report)
	}
	companyID := tenant.FromContext(ctx).CompanyID
	row, err := s.deps.CRUD.Get(ctx, "Company", companyID)
	if err != nil {
		return nil, fmt.Errorf("schedules: read the company: %w", err)
	}
	company, err := mailqueue.LoadCompany(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return nil, err
	}
	out := &made{company: company}
	out.from, out.to = span(schedule.Period, companyday.Date(due, company.Location), conv.ToInt(row["fiscal_year_start"]))
	result, err := s.reader.Call(ctx, k.function, k.payload(out.from, out.to))
	if err != nil {
		return nil, err
	}
	if k.openItems != "" {
		data := reportdoc.AgingData{Report: result}
		// Somebody may read the totals and not the documents behind them.
		if s.reader.Check(ctx, openItemsFunction) == nil {
			if data.OpenItems, err = s.reader.Call(ctx, openItemsFunction, map[string]any{
				"side": k.openItems, "as_of": out.to.Format(time.DateOnly),
			}); err != nil {
				return nil, err
			}
		}
		result = data
	}
	out.doc, err = reportdoc.Build(k.id, result, reportdoc.Options{
		From: out.from, To: out.to, At: s.deps.Now(ctx).In(company.Location),
		Currency: conv.AsString(row["currency"]), AgingLimits: financesettings.AgingBuckets(financesettings.Settings(row["settings"])),
	})
	if err != nil {
		return nil, err
	}
	out.files, err = out.doc.Files(company.Name + " " + schedule.Name + " " + out.to.Format(time.DateOnly))
	return out, err
}

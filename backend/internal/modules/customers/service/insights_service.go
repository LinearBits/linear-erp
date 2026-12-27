package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	defaultInsightDays  = 365
	minInsightDays      = 30
	maxInsightDays      = 730
	defaultInsightLimit = 25
	maxInsightLimit     = 100
	// maxScoredCustomers bounds one scoring: the biggest spenders of the
	// window. Past it the summary says the base was cut.
	maxScoredCustomers = 20000
)

// CustomerInsightsRequest is the payload of getCustomerInsights. Left out,
// the last 365 days are scored and each list holds 25 customers.
type CustomerInsightsRequest struct {
	// Days is the length of the window ending today (30 to 730).
	Days int `json:"days"`
	// Limit caps each list (1 to 100).
	Limit int `json:"limit"`
}

// NamedScore is a customer's score with who they are.
type NamedScore struct {
	CustomerScore
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// CustomerInsights is the customer base scored on how recently, how often
// and how much each customer bought.
type CustomerInsights struct {
	AsOf    string         `json:"as_of"`
	Days    int            `json:"days"`
	Summary InsightSummary `json:"summary"`
	// Best are the customers of the best segments, biggest spender first.
	Best []NamedScore `json:"best"`
	// WinBack are the customers whose next purchase is late by their own
	// rhythm, the most valuable first.
	WinBack []NamedScore `json:"win_back"`
	// Truncated: more customers bought in the window than one scoring reads;
	// the smallest spenders were left out.
	Truncated bool `json:"truncated"`
}

// Insights scores the customer base from the sales module's figures.
type Insights struct {
	deps  pluginkit.ServiceDeps
	authz plugincaps.AuthorizationPort
}

// NewInsights constructs the customer insights service.
func NewInsights(deps pluginkit.ServiceDeps) *Insights {
	return &Insights{deps: deps, authz: pluginkit.AuthorizationFromRegistry(deps.Registry)}
}

// RegisterInsightFunctions wires getCustomerInsights: a read of the whole
// customer base, behind customer:view.
func RegisterInsightFunctions(registry *functions.Registry, svc *Insights) {
	functions.RegisterTyped(registry, "getCustomerInsights", svc.GetCustomerInsights,
		functions.WithPermission("customer", plugincaps.ActionView), functions.WithReadOnly())
}

// GetCustomerInsights scores every customer who bought in the window (see
// ScoreCustomers) from the sales and returns the sales module counts toward
// revenue, on the company's calendar. It is a view of the whole base: a role
// limited to its own records is refused.
func (s *Insights) GetCustomerInsights(ctx context.Context, req CustomerInsightsRequest) (*CustomerInsights, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Insights.GetCustomerInsights")
	defer span.End()
	out, err := s.customerInsights(ctx, req)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

func (s *Insights) customerInsights(ctx context.Context, req CustomerInsightsRequest) (*CustomerInsights, error) {
	days, limit := req.Days, req.Limit
	if days == 0 {
		days = defaultInsightDays
	}
	if days < minInsightDays || days > maxInsightDays {
		return nil, apperr.Validation(fmt.Sprintf("days must be from %d to %d", minInsightDays, maxInsightDays))
	}
	if limit == 0 {
		limit = defaultInsightLimit
	}
	if limit < 1 || limit > maxInsightLimit {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxInsightLimit))
	}
	if s.authz != nil && plugincaps.SeesPartOfCompany(ctx, s.authz, "customer") {
		return nil, apperr.Forbidden("customer insights are not available to roles limited to part of the company's records")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required for customer insights")
	}
	if s.deps.Registry == nil {
		return nil, apperr.ServiceUnavailable("customer insights need the sales or finance module")
	}
	sales, salesOn, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.SalesReportingCapability)
	if err != nil {
		return nil, fmt.Errorf("resolve sales reporting: %w", err)
	}
	finance, financeOn, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.FinanceDocumentsCapability)
	if err != nil {
		return nil, fmt.Errorf("resolve finance documents: %w", err)
	}
	if !salesOn && !financeOn {
		return nil, apperr.ServiceUnavailable("customer insights need the sales or finance module")
	}

	loc := s.companyLocation(ctx, scope.CompanyID)
	now := s.deps.Now(ctx).In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	localMidnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	window := plugincaps.SalesWindow{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Start: localMidnight.AddDate(0, 0, -days+1), End: localMidnight.AddDate(0, 0, 1), TZ: loc.String(),
	}
	var parts [][]plugincaps.CustomerPurchases
	if salesOn {
		salesRows, err := sales.PurchasesByCustomer(ctx, window, maxScoredCustomers+1)
		if err != nil {
			return nil, fmt.Errorf("read purchases per customer: %w", err)
		}
		parts = append(parts, salesRows)
	}
	if financeOn {
		invoiceRows, err := finance.InvoicedByCustomer(ctx, window)
		if err != nil {
			return nil, fmt.Errorf("read invoiced purchases per customer: %w", err)
		}
		parts = append(parts, invoiceRows)
	}
	rows := mergeCustomerPurchases(parts...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Spent != rows[j].Spent {
			return rows[i].Spent > rows[j].Spent
		}
		return rows[i].CustomerID < rows[j].CustomerID
	})
	out := &CustomerInsights{AsOf: today.Format(time.DateOnly), Days: days}
	if len(rows) > maxScoredCustomers {
		rows, out.Truncated = rows[:maxScoredCustomers], true
	}
	purchases := make([]Purchases, 0, len(rows))
	for _, row := range rows {
		purchases = append(purchases, Purchases{
			CustomerID: row.CustomerID, Orders: int(row.Orders), Spent: row.Spent, First: row.First, Last: row.Last,
		})
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	scores, summary := ScoreCustomers(purchases, today, days, decimals)
	out.Summary = summary

	best := make([]CustomerScore, 0, limit)
	for _, score := range scores {
		if len(best) == limit {
			break
		}
		if score.Segment == SegmentChampions || score.Segment == SegmentLoyal {
			best = append(best, score)
		}
	}
	winBack := WinBack(scores, limit)
	names := s.customerNames(ctx, scope, append(append([]CustomerScore{}, best...), winBack...))
	out.Best, out.WinBack = named(best, names), named(winBack, names)
	return out, nil
}

type contact struct{ name, email, phone string }

func named(scores []CustomerScore, names map[string]contact) []NamedScore {
	out := make([]NamedScore, 0, len(scores))
	for _, score := range scores {
		c := names[score.CustomerID]
		out = append(out, NamedScore{CustomerScore: score, Name: c.name, Email: c.email, Phone: c.phone})
	}
	return out
}

// customerNames reads who the listed customers are, in one read. One that
// was deleted since keeps an empty name; an archived one is still named.
func (s *Insights) customerNames(ctx context.Context, scope tenant.ResolvedScope, scores []CustomerScore) map[string]contact {
	out := make(map[string]contact, len(scores))
	if s.deps.CRUD == nil {
		return out
	}
	ids := make([]any, 0, len(scores))
	for _, score := range scores {
		if _, listed := out[score.CustomerID]; !listed {
			out[score.CustomerID] = contact{}
			ids = append(ids, score.CustomerID)
		}
	}
	if len(ids) == 0 {
		return out
	}
	rows, _, err := s.deps.CRUD.List(ctx, "Customer", map[string]any{
		"id": map[string]any{"$in": ids}, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"include_archived": true, "__skip_total": true,
	}, int32(len(ids)), 0)
	if err != nil {
		logging.LogInfraWarning(ctx, "customers.insights.customer_names_failed", "customers.Insights.customerNames", "list_customers", err)
		for id := range out {
			out[id] = contact{name: "Unnamed customer"}
		}
		return out
	}
	for _, row := range rows {
		id := conv.AsString(row["id"])
		row = s.readableContact(ctx, row)
		out[id] = contact{
			name:  strings.TrimSpace(conv.AsString(row["full_name"])),
			email: strings.TrimSpace(conv.AsString(row["email"])),
			phone: strings.TrimSpace(conv.AsString(row["phone"])),
		}
	}
	return out
}

// readableContact leaves out the customer fields the caller's role may not
// read (a role that hides email or phone), as getCustomer does. Without an
// authorization port nothing but the name is shown.
func (s *Insights) readableContact(ctx context.Context, row map[string]any) map[string]any {
	if s.authz == nil {
		return map[string]any{"full_name": row["full_name"]}
	}
	return s.authz.StripReadRestrictedFields(ctx, "Customer", row)
}

// mergeCustomerPurchases combines per-customer purchase summaries from sales
// and invoiced-only sources into one customer list.
func mergeCustomerPurchases(parts ...[]plugincaps.CustomerPurchases) []plugincaps.CustomerPurchases {
	place := map[string]int{}
	var out []plugincaps.CustomerPurchases
	utcDay := func(t time.Time) time.Time {
		if t.IsZero() {
			return t
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	for _, rows := range parts {
		for _, row := range rows {
			first, last := utcDay(row.First), utcDay(row.Last)
			i, seen := place[row.CustomerID]
			if !seen {
				place[row.CustomerID] = len(out)
				out = append(out, plugincaps.CustomerPurchases{
					CustomerID: row.CustomerID, Orders: row.Orders, Spent: row.Spent, First: first, Last: last,
				})
				continue
			}
			out[i].Orders += row.Orders
			out[i].Spent += row.Spent
			if !first.IsZero() && (out[i].First.IsZero() || first.Before(out[i].First)) {
				out[i].First = first
			}
			if !last.IsZero() && last.After(out[i].Last) {
				out[i].Last = last
			}
		}
	}
	return out
}

// companyLocation is the company's timezone, UTC when unset or unknown.
func (s *Insights) companyLocation(ctx context.Context, companyID string) *time.Location {
	if s.deps.CRUD == nil {
		return time.UTC
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	name := strings.TrimSpace(conv.AsString(company["timezone"]))
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

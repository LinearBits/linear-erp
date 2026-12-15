package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	defaultCollectionAccounts = 50
	maxCollectionAccounts     = 200
	// collectionInvoicesPerAccount caps the overdue invoices listed on each
	// account of the worklist.
	collectionInvoicesPerAccount = 10
	// collectionLookups is how many customers are read at once.
	collectionLookups = 8
)

// CollectionsRequest is the payload of getCollectionsWorklist. Left out, the
// worklist holds the 50 heaviest accounts under the default policy.
type CollectionsRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Limit caps the accounts listed (1 to 200).
	Limit int `json:"limit"`
	// Policy sets the days past due at which each stage starts: each from 1
	// to 365 and later than the stage before it.
	Policy *CollectionPolicy `json:"policy"`
}

func (r CollectionsRequest) policy() (CollectionPolicy, error) {
	if r.Policy == nil {
		return DefaultCollectionPolicy(), nil
	}
	p := *r.Policy
	steps := []int{p.ReminderDays, p.SecondNoticeDays, p.FinalNoticeDays, p.EscalateDays}
	for i, days := range steps {
		if days < 1 || days > 365 {
			return p, apperr.Validation("each collection stage must start from 1 to 365 days past due")
		}
		if i > 0 && days <= steps[i-1] {
			return p, apperr.Validation("each collection stage must start later than the one before it")
		}
	}
	return p, nil
}

// CollectionEntry is one account of the worklist with who the customer is.
type CollectionEntry struct {
	CollectionAccount
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
	// OverCreditLimit: the customer buys on credit and owes more than their
	// limit.
	OverCreditLimit bool `json:"over_credit_limit"`
}

// CollectionsWorklist is who to chase for payment, in order.
type CollectionsWorklist struct {
	AsOf    string            `json:"as_of"`
	Policy  CollectionPolicy  `json:"policy"`
	Summary CollectionSummary `json:"summary"`
	// Accounts are the customers with something past due, the heaviest first,
	// cut to the limit.
	Accounts []CollectionEntry `json:"accounts"`
	// Truncated: more accounts are past due than the limit lists.
	Truncated bool `json:"truncated"`
}

// GetCollectionsWorklist ranks the customers with receivables past due (see
// BuildCollections) from the open items finance has now, on the company's
// calendar, with each customer's contact details and whether they are over
// their credit limit. It names the stage each account has reached; it sends
// nothing.
func (s *DefaultReportService) GetCollectionsWorklist(ctx context.Context, req CollectionsRequest) (*CollectionsWorklist, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetCollectionsWorklist")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	policy, err := req.policy()
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultCollectionAccounts
	}
	if limit < 1 || limit > maxCollectionAccounts {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxCollectionAccounts))
	}
	ctx = logging.WithOperation(ctx, "reports", "GetCollectionsWorklist")
	_, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID})
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.collections.scope_resolve_failed", fmt.Errorf("resolve report scope: %w", err))
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	now := time.Now().In(loc)
	today := calendarDay(now, loc)
	items, err := s.financeLookup.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, plugincaps.SubledgerReceivable, now)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.collections.open_items_failed", fmt.Errorf("receivable open items: %w", err))
	}
	docs := make([]OpenDoc, 0, len(items))
	for _, it := range items {
		doc := OpenDoc{ID: it.ID, Number: it.Number, PartyID: it.PartyID, Amount: it.Amount}
		if !it.Date.IsZero() {
			doc.Date = documentDay(it.Date, loc)
		}
		if !it.DueDate.IsZero() {
			doc.Due = documentDay(it.DueDate, loc)
		}
		if doc.Date.IsZero() && doc.Due.IsZero() {
			// A document with no date at all is due now.
			doc.Date = today
		}
		docs = append(docs, doc)
	}
	_, decimals := s.companyAging(ctx, resolved.CompanyID)
	accounts, summary := BuildCollections(docs, today, policy, collectionInvoicesPerAccount, decimals)
	out := &CollectionsWorklist{
		AsOf: today.Format(time.DateOnly), Policy: policy, Summary: summary,
		Accounts: make([]CollectionEntry, 0, min(limit, len(accounts))),
	}
	if len(accounts) > limit {
		accounts, out.Truncated = accounts[:limit], true
	}
	for _, account := range accounts {
		out.Accounts = append(out.Accounts, CollectionEntry{CollectionAccount: account})
	}
	s.nameAccounts(ctx, out.Accounts)
	return out, nil
}

// nameAccounts fills in who each account's customer is, a few at a time. A
// customer the caller cannot read, or deleted since, keeps their figures
// without a name; so does the account of invoices that name no customer.
func (s *DefaultReportService) nameAccounts(ctx context.Context, accounts []CollectionEntry) {
	if s.authz != nil && s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "customer", plugincaps.ActionView) != nil {
		return
	}
	customers := s.customerLookup(ctx)
	if customers == nil {
		return
	}
	var group errgroup.Group
	group.SetLimit(collectionLookups)
	var mu sync.Mutex
	for i := range accounts {
		if accounts[i].PartyID == "" {
			continue
		}
		group.Go(func() error {
			info, err := customers.GetCustomer(ctx, accounts[i].PartyID)
			if err != nil || info == nil {
				return nil
			}
			visible := s.readableCustomer(ctx, info)
			mu.Lock()
			defer mu.Unlock()
			entry := &accounts[i]
			entry.Name, entry.Email, entry.Phone = visible.Name, visible.Email, visible.Phone
			entry.OverCreditLimit = visible.AllowCredit && visible.CreditLimit > 0 && visible.CreditUsed > visible.CreditLimit
			return nil
		})
	}
	_ = group.Wait()
}

// readableCustomer is info without what the caller's role may not read of a
// customer (its field permissions): a hidden credit limit or balance leaves
// the account unmarked as over its limit.
func (s *DefaultReportService) readableCustomer(ctx context.Context, info *plugincaps.CustomerInfo) plugincaps.CustomerInfo {
	out := *info
	if s.authz == nil {
		return out
	}
	kept := s.authz.StripReadRestrictedFields(ctx, "Customer", map[string]any{
		"full_name": info.Name, "email": info.Email, "phone": info.Phone,
		"credit_limit": info.CreditLimit, "account_balance": info.CreditUsed,
	})
	if _, ok := kept["full_name"]; !ok {
		out.Name = ""
	}
	if _, ok := kept["email"]; !ok {
		out.Email = ""
	}
	if _, ok := kept["phone"]; !ok {
		out.Phone = ""
	}
	_, limit := kept["credit_limit"]
	_, balance := kept["account_balance"]
	if !limit || !balance {
		out.AllowCredit = false
	}
	return out
}

// customerLookup resolves the customers module's lookup for this call; nil
// when customers is not built or is off for the tenant.
func (s *DefaultReportService) customerLookup(ctx context.Context) plugincaps.CustomerLookupPort {
	if s.deps.Registry == nil {
		return nil
	}
	port, err := pluginkit.NewPort(s.deps.Registry, pluginkit.CustomerLookupCapability).Resolve(ctx)
	if err != nil {
		return nil
	}
	return port
}

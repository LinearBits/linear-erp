package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/platform/collectionsettings"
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
// worklist holds the 50 heaviest accounts under the company's policy.
type CollectionsRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Limit caps the accounts listed (1 to 200).
	Limit int `json:"limit"`
	// Policy sets the days past due at which each stage starts: each from 1
	// to 365 and later than the stage before it. Left out, the company's own
	// (Settings > Late payments).
	Policy *collections.Policy `json:"policy"`
}

func (r CollectionsRequest) policy(company collections.Policy) (collections.Policy, error) {
	if r.Policy == nil {
		return company, nil
	}
	p := *r.Policy
	if !p.Valid() {
		return p, apperr.Validation("each collection stage must start from 1 to 365 days past due, and later than the one before it")
	}
	return p, nil
}

// CollectionEntry is one account of the worklist with who the customer is.
type CollectionEntry struct {
	collections.Account
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
	// OverCreditLimit: the customer buys on credit and owes more than their
	// limit.
	OverCreditLimit bool `json:"over_credit_limit"`
	// LastNotice is the last reminder emailed to the customer and LastContact
	// the last call or message about late payment in their log.
	LastNotice  *plugincaps.CollectionNotice  `json:"last_notice,omitempty"`
	LastContact *plugincaps.CollectionContact `json:"last_contact,omitempty"`
}

// CollectionsWorklist is who to chase for payment, in order.
type CollectionsWorklist struct {
	AsOf    string              `json:"as_of"`
	Policy  collections.Policy  `json:"policy"`
	Summary collections.Summary `json:"summary"`
	// Automatic: the company has reminders emailed by themselves.
	Automatic bool `json:"automatic"`
	// Accounts are the customers with something past due, the heaviest first,
	// cut to the limit.
	Accounts []CollectionEntry `json:"accounts"`
	// Truncated: more accounts are past due than the limit lists.
	Truncated bool `json:"truncated"`
}

// GetCollectionsWorklist ranks the customers with receivables past due (see
// collections.Build) from the open items finance has now, on the company's
// calendar, with each customer's contact details and whether they are over
// their credit limit, the last reminder they were sent and the last call about
// it. It names the stage each account has reached; it sends nothing.
func (s *DefaultReportService) GetCollectionsWorklist(ctx context.Context, req CollectionsRequest) (*CollectionsWorklist, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetCollectionsWorklist")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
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
	settings, err := collectionsettings.Load(ctx, s.repo, resolved.CompanyID)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.collections.settings_failed", fmt.Errorf("late payment settings: %w", err))
	}
	policy, err := req.policy(settings.Policy)
	if err != nil {
		return nil, err
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	now := time.Now().In(loc)
	today := calendarDay(now, loc)
	items, err := s.financeLookup.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, plugincaps.SubledgerReceivable, now)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.collections.open_items_failed", fmt.Errorf("receivable open items: %w", err))
	}
	docs := make([]collections.Doc, 0, len(items))
	for _, it := range items {
		docs = append(docs, collections.NewDoc(it.ID, it.Number, it.PartyID, it.Date, it.DueDate, it.Amount, loc, today))
	}
	_, decimals, err := s.companyAging(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	accounts, summary := collections.Build(docs, today, policy, collectionInvoicesPerAccount, decimals)
	out := &CollectionsWorklist{
		AsOf: today.Format(time.DateOnly), Policy: policy, Summary: summary, Automatic: settings.Automatic,
		Accounts: make([]CollectionEntry, 0, min(limit, len(accounts))),
	}
	if len(accounts) > limit {
		accounts, out.Truncated = accounts[:limit], true
	}
	for _, account := range accounts {
		out.Accounts = append(out.Accounts, CollectionEntry{Account: account})
	}
	s.nameAccounts(ctx, out.Accounts)
	if err := s.addCollectionActivity(ctx, resolved.TenantID, resolved.CompanyID, out.Accounts); err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.collections.activity_failed", fmt.Errorf("reminders sent: %w", err))
	}
	return out, nil
}

// addCollectionActivity adds the last reminder and the last contact of each
// account's customer.
func (s *DefaultReportService) addCollectionActivity(ctx context.Context, tenantID, companyID string, accounts []CollectionEntry) error {
	ids := make([]string, 0, len(accounts))
	for _, account := range accounts {
		if account.PartyID != "" {
			ids = append(ids, account.PartyID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	activity, err := s.financeLookup.CollectionActivity(ctx, tenantID, companyID, ids)
	if err != nil {
		return err
	}
	for i := range accounts {
		last := activity[accounts[i].PartyID]
		accounts[i].LastNotice, accounts[i].LastContact = last.Notice, last.Contact
	}
	return nil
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
	group, _ := safe.NewErrGroup(ctx)
	group.SetLimit(collectionLookups)
	var mu sync.Mutex
	for i := range accounts {
		if accounts[i].PartyID == "" {
			continue
		}
		group.Go("reports.collections.customer_lookup", func(gctx context.Context) error {
			info, err := customers.GetCustomer(gctx, accounts[i].PartyID)
			if err != nil || info == nil {
				return nil
			}
			visible := s.readableCustomer(gctx, info)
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

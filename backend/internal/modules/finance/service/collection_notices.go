package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/collectionsettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxNoticeSubject = 200
	// noticeSendWindow is how long a notice may be on its way: after it, the
	// server that was sending it is taken to have stopped.
	noticeSendWindow = 10 * time.Minute
	// noticeHistory caps the reminders and contacts read of one customer.
	noticeHistory = 100
)

// collectionCompany is what writing a company's reminders needs.
type collectionCompany struct {
	tenant.ResolvedScope
	name     string
	email    string
	base     string
	loc      *time.Location
	now      time.Time
	today    time.Time
	settings collectionsettings.Settings
}

func (s *DefaultService) collectionCompany(ctx context.Context, now time.Time) (*collectionCompany, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	company, err := hookRow(s.Repo().Get(ctx, "Company", resolved.CompanyID))
	if err != nil {
		return nil, fmt.Errorf("load the company: %w", err)
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	settings, err := collectionsettings.Load(ctx, s.Repo(), resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	loc := companyday.LocationNamed(crud.Stringify(company["timezone"]))
	return &collectionCompany{
		ResolvedScope: resolved, name: strings.TrimSpace(crud.Stringify(company["name"])), base: base,
		email: mailqueue.ValidAddress(crud.Stringify(company["email"])),
		loc:   loc, now: now.In(loc), today: companyday.Date(now, loc), settings: settings,
	}, nil
}

// PreviewCollectionNotice is the reminder a customer would get, for the caller
// to read and change before it is sent.
func (s *DefaultService) PreviewCollectionNotice(ctx context.Context, req types.CollectionNoticeRequest) (*types.CollectionNoticeDraft, error) {
	company, err := s.collectionCompany(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	draft, _, err := s.collectionDraft(ctx, company, req)
	if err != nil {
		return nil, err
	}
	draft.EmailReady = s.deps.EmailSvc != nil && s.deps.EmailSvc.Available()
	return draft, nil
}

// collectionDraft writes the reminder from what the customer owes now. The
// notice it returns is ready to be kept, but for its key.
func (s *DefaultService) collectionDraft(ctx context.Context, company *collectionCompany, req types.CollectionNoticeRequest) (*types.CollectionNoticeDraft, *types.CollectionNotice, error) {
	stage := strings.TrimSpace(req.Stage)
	if stage != "" && !slices.Contains(collections.NoticeStages, stage) {
		return nil, nil, apperr.Validation("choose a reminder, a second notice or a final notice")
	}
	customer, err := s.collectionCustomer(ctx, company, req.CustomerID)
	if err != nil {
		return nil, nil, err
	}
	customerID := crud.Stringify(customer["id"])
	items, err := s.financeRepo.PartyOpenItems(ctx, company.TenantID, company.CompanyID, types.SideReceivable, customerID, company.now)
	if err != nil {
		return nil, nil, err
	}
	account := overdueAccount(items, company, "", company.base)
	if account == nil {
		return nil, nil, apperr.Validation("nothing this customer owes is past its due date")
	}
	draft := &types.CollectionNoticeDraft{
		CustomerID: customerID, CustomerName: crud.Stringify(customer["full_name"]),
		StageReached: account.Stage, Stage: stage, DaysOverdue: account.DaysOverdue,
		To: strings.TrimSpace(req.To), Totals: collectionTotals(items, company),
	}
	if draft.Stage == "" {
		draft.Stage = noticeStageFor(account.Stage)
	}
	if draft.To == "" {
		if draft.To, err = s.noticeRecipients(ctx, customer); err != nil {
			return nil, nil, err
		}
	}
	wording := noticeWording(draft, company)
	draft.Subject, draft.Message = strings.TrimSpace(req.Subject), strings.TrimSpace(req.Message)
	if draft.Subject == "" {
		draft.Subject = wording.subject
	}
	if draft.Message == "" {
		draft.Message = wording.message
	}
	notice := &types.CollectionNotice{
		ID: uuid.NewString(), TenantID: company.TenantID, CompanyID: company.CompanyID, CustomerID: customerID,
		Stage: draft.Stage, OldestInvoiceID: account.Invoices[0].ID, InvoiceIDs: []string{}, DaysOverdue: account.DaysOverdue,
		Amount: account.Overdue, ToEmail: draft.To, Subject: draft.Subject, Message: draft.Message,
		Status: types.NoticeSending, CreatedByID: tenant.FromContext(ctx).UserID,
	}
	for _, total := range draft.Totals {
		for _, invoice := range total.Invoices {
			notice.InvoiceIDs = append(notice.InvoiceIDs, invoice.ID)
		}
	}
	return draft, notice, nil
}

// collectionCustomer is the customer as the caller's role may read it: an
// address the role cannot see is not shown to it, nor written to unseen.
func (s *DefaultService) collectionCustomer(ctx context.Context, company *collectionCompany, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("choose a customer")
	}
	customer, err := s.Repo().Get(ctx, "Customer", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if customer == nil || crud.Stringify(customer["company_id"]) != company.CompanyID {
		return nil, apperr.NotFound("Customer", id)
	}
	if s.authz == nil || tenant.FromContext(ctx).UserID == "" {
		return customer, nil
	}
	return s.authz.StripReadRestrictedFields(ctx, "Customer", customer), nil
}

// overdueAccount is the customer's position over their items in one currency
// ("" for all, in base currency), nil when nothing in it is past due.
func overdueAccount(items []types.OpenItemRow, company *collectionCompany, currency, code string) *collections.Account {
	docs := make([]collections.Doc, 0, len(items))
	for _, it := range items {
		amount := it.Amount
		if currency != "" {
			if itemCurrency(it, company.base) != currency {
				continue
			}
			amount = it.ForeignAmount
		}
		docs = append(docs, collections.NewDoc(it.ID, it.Number, "customer", it.Date, it.DueDate, amount, company.loc, company.today))
	}
	accounts, _ := collections.Build(docs, company.today, company.settings.Policy, len(docs), money.Decimals(code))
	if len(accounts) == 0 || len(accounts[0].Invoices) == 0 {
		return nil
	}
	return &accounts[0]
}

func itemCurrency(it types.OpenItemRow, base string) string {
	if code := strings.ToUpper(strings.TrimSpace(it.Currency)); code != "" {
		return code
	}
	return base
}

func collectionTotals(items []types.OpenItemRow, company *collectionCompany) []types.CollectionNoticeTotal {
	var codes []string
	for _, it := range items {
		if code := itemCurrency(it, company.base); !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	sort.Slice(codes, func(i, j int) bool {
		if (codes[i] == company.base) != (codes[j] == company.base) {
			return codes[i] == company.base
		}
		return codes[i] < codes[j]
	})
	totals := []types.CollectionNoticeTotal{}
	for _, code := range codes {
		account := overdueAccount(items, company, code, code)
		if account == nil {
			continue
		}
		total := types.CollectionNoticeTotal{Currency: code, Decimals: money.Decimals(code), Overdue: account.Overdue, Credits: account.Credits}
		for _, invoice := range account.Invoices {
			total.Invoices = append(total.Invoices, types.CollectionNoticeInvoice(invoice))
		}
		totals = append(totals, total)
	}
	return totals
}

// SendCollectionNotice emails the customer the reminder and keeps it. A
// customer is written to once a day at each stage.
func (s *DefaultService) SendCollectionNotice(ctx context.Context, req types.CollectionNoticeRequest) (*types.CollectionNotice, error) {
	if s.deps.EmailSvc == nil || !s.deps.EmailSvc.Available() {
		return nil, apperr.ServiceUnavailable("Email delivery is not configured")
	}
	company, err := s.collectionCompany(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	draft, notice, err := s.collectionDraft(ctx, company, req)
	if err != nil {
		return nil, err
	}
	if notice.ToEmail == "" {
		return nil, apperr.Validation("the customer has no email address; enter one to send it to").WithDetails(map[string]any{"field": "to"})
	}
	if notice.ToEmail, err = noticeAddresses(notice.ToEmail); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(notice.Subject) > maxNoticeSubject || strings.ContainsAny(notice.Subject, "\r\n") {
		return nil, apperr.Validation(fmt.Sprintf("the subject is one line of at most %d characters", maxNoticeSubject)).WithDetails(map[string]any{"field": "subject"})
	}
	if utf8.RuneCountInString(notice.Message) > collectionsettings.MaxMessage {
		return nil, apperr.Validation(fmt.Sprintf("the message is at most %d characters", collectionsettings.MaxMessage)).WithDetails(map[string]any{"field": "message"})
	}
	notice.DedupeKey = "hand|" + notice.CustomerID + "|" + notice.Stage + "|" + company.today.Format(time.DateOnly)
	claim := func(ctx context.Context, kept *types.CollectionNotice) error {
		switch {
		case kept == nil || kept.Status == types.NoticeFailed:
			return nil
		case kept.Status == types.NoticeSent:
			return apperr.Conflict("this was already sent to the customer today")
		case time.Since(kept.UpdatedAt) < noticeSendWindow:
			return apperr.Conflict("this is being sent now; look again in a few minutes")
		}
		return nil
	}
	return s.deliverNotice(ctx, company, draft, notice, claim)
}

func noticeAddresses(raw string) (string, error) {
	to, err := email.Addresses(raw)
	if err != nil {
		return "", apperr.Validation(err.Error()).WithDetails(map[string]any{"field": "to"})
	}
	return strings.Join(to, ", "), nil
}

// noticeRecipients is where the customer's reminders go. An address the caller's
// role hides is left out, as collectionCustomer leaves out the customer's own.
func (s *DefaultService) noticeRecipients(ctx context.Context, customer map[string]any) (string, error) {
	to, err := pluginkit.InvoiceAddresses(ctx, s.deps.Registry, crud.Stringify(customer["id"]), crud.Stringify(customer["email"]))
	if err != nil {
		return "", err
	}
	joined := strings.Join(to, ", ")
	if s.authz != nil && tenant.FromContext(ctx).UserID != "" && plugincaps.ShownCustomerEmail(ctx, s.authz, joined) != joined {
		return "", nil
	}
	return joined, nil
}

// deliverNotice keeps the notice as being sent, sends it and says how it went.
// claim refuses it, under the customer's lock, given what is already kept under
// its key. The email goes out after the row is committed, so a server that
// stops in between leaves a row that says so and no second email.
func (s *DefaultService) deliverNotice(ctx context.Context, company *collectionCompany, draft *types.CollectionNoticeDraft, notice *types.CollectionNotice, claim func(context.Context, *types.CollectionNotice) error) (*types.CollectionNotice, error) {
	addresses, err := email.Addresses(notice.ToEmail)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	html, err := renderNoticeEmail(draft, company)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := s.financeRepo.LockCollectionCustomer(ctx, company.TenantID, company.CompanyID, notice.CustomerID); err != nil {
			return err
		}
		kept, err := s.financeRepo.CollectionNoticeByKey(ctx, company.TenantID, company.CompanyID, notice.DedupeKey)
		if err != nil {
			return err
		}
		if err := claim(ctx, kept); err != nil {
			return err
		}
		if err := s.financeRepo.SaveCollectionNotice(ctx, notice); err != nil {
			return err
		}
		return announceNotice(ctx, kept, notice)
	})
	if err != nil {
		return nil, err
	}
	sending := *notice
	reached, sendErr := email.SendEach(ctx, s.deps.EmailSvc.SendAsCompany, email.Message{
		FromName: company.name, ReplyTo: company.email, Subject: notice.Subject, HTML: html,
	}, addresses)
	notice.Status = types.NoticeSent
	if len(reached) == 0 {
		notice.Status = types.NoticeFailed
	} else {
		notice.ToEmail = strings.Join(reached, ", ")
		notice.NotDelivered = strings.Join(slices.DeleteFunc(addresses, func(address string) bool { return slices.Contains(reached, address) }), ", ")
	}
	var refusal *email.Refusal
	putOff := notice.Status == types.NoticeFailed && errors.As(sendErr, &refusal) && !refusal.Again.IsZero()
	// The caller going away does not undo the email.
	kept := context.WithoutCancel(ctx)
	if err := s.withTx(kept, func(ctx context.Context, _ db.Tx) error {
		if err := s.financeRepo.FinishCollectionNotice(ctx, company.TenantID, company.CompanyID, notice.ID, notice.Status, notice.ToEmail, putOff); err != nil {
			return err
		}
		if err := s.recordAudit(ctx, company.TenantID, company.CompanyID, "customer", notice.CustomerID, "collection_notice_"+notice.Status, map[string]any{
			"notice_id": notice.ID, "stage": notice.Stage, "automatic": notice.Automatic, "invoice_ids": notice.InvoiceIDs,
		}); err != nil {
			return err
		}
		stored, err := s.financeRepo.CollectionNoticeByKey(ctx, company.TenantID, company.CompanyID, notice.DedupeKey)
		if err != nil || stored == nil {
			return err
		}
		return announceNotice(rulehooks.Settled(ctx), &sending, stored)
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "finance.collection_notice.finish_failed",
			slog.String("notice_id", notice.ID), slog.String("status", notice.Status), logging.ErrorAttr(err))
	}
	if sendErr != nil {
		logging.InfraEvent(ctx, slog.LevelError, "finance.collection_notice.email_failed",
			slog.String("notice_id", notice.ID), slog.String("customer_id", notice.CustomerID),
			slog.Int("addresses", len(addresses)), slog.Int("reached", len(reached)), logging.ErrorAttr(sendErr))
	}
	if len(reached) == 0 {
		return nil, email.DeliveryFailed(sendErr)
	}
	sentAt := time.Now()
	notice.SentAt = &sentAt
	return notice, nil
}

const collectionNoticeEntity = "CollectionNotice"

// announceNotice tells the company's workflows that a reminder is on its way,
// left or did not go. before is the notice as it was kept, nil for a new one.
func announceNotice(ctx context.Context, before, notice *types.CollectionNotice) error {
	if before == nil {
		return crud.PublishCreated(ctx, collectionNoticeEntity, notice.ID, noticeEvent(notice))
	}
	return crud.PublishUpdated(ctx, collectionNoticeEntity, notice.ID, noticeEvent(before), noticeEvent(notice))
}

func noticeEvent(n *types.CollectionNotice) map[string]any {
	return map[string]any{
		"id": n.ID, "tenant_id": n.TenantID, "company_id": n.CompanyID, "status": n.Status,
		"customer_id": n.CustomerID, "stage": n.Stage, "oldest_invoice_id": n.OldestInvoiceID, "invoice_ids": n.InvoiceIDs,
		"days_overdue": n.DaysOverdue, "amount": n.Amount, "to_email": n.ToEmail, "subject": n.Subject, "message": n.Message,
		"automatic": n.Automatic, "attempts": n.Attempts, "sent_at": n.SentAt, "created_by_id": conv.NullIfEmpty(n.CreatedByID),
		"created_at": n.CreatedAt, "updated_at": n.UpdatedAt,
	}
}

// LogCollectionContact keeps a call or message about late payment in the
// customer's log. A promise or a dispute holds back automatic reminders.
func (s *DefaultService) LogCollectionContact(ctx context.Context, req types.CollectionContactRequest) (*types.CollectionHistory, error) {
	company, err := s.collectionCompany(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	contact := plugincaps.CollectionContact{
		CustomerID: strings.TrimSpace(req.CustomerID), Channel: strings.TrimSpace(req.Channel), Outcome: strings.TrimSpace(req.Outcome),
		PromisedDate: strings.TrimSpace(req.PromisedDate), Note: strings.TrimSpace(req.Note),
	}
	if contact.CustomerID == "" {
		return nil, apperr.Validation("choose a customer")
	}
	if contact.Channel == "" {
		contact.Channel = "call"
	}
	if utf8.RuneCountInString(contact.Note) > collectionsettings.MaxMessage {
		return nil, apperr.Validation(fmt.Sprintf("the note is at most %d characters", collectionsettings.MaxMessage)).WithDetails(map[string]any{"field": "note"})
	}
	if contact.Outcome == plugincaps.CollectionPromised {
		day, err := time.Parse(time.DateOnly, contact.PromisedDate)
		if err != nil || day.Before(company.today) || day.After(company.today.AddDate(1, 0, 0)) {
			return nil, apperr.Validation("enter the day the customer promised to pay: today or later, within a year").WithDetails(map[string]any{"field": "promised_date"})
		}
	} else {
		contact.PromisedDate = ""
	}
	port, ok, err := s.collectionContacts(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.NotImplemented("turn on the Customers app to keep a customer's log")
	}
	if err := port.LogCollectionContact(ctx, contact); err != nil {
		return nil, err
	}
	return s.GetCollectionHistory(ctx, types.CollectionHistoryRequest{CustomerID: contact.CustomerID})
}

// GetCollectionHistory lists the reminders sent to a customer and the contacts
// with them about late payment.
func (s *DefaultService) GetCollectionHistory(ctx context.Context, req types.CollectionHistoryRequest) (*types.CollectionHistory, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" {
		return nil, apperr.Validation("choose a customer")
	}
	out := &types.CollectionHistory{Notices: []types.CollectionNotice{}, Contacts: []plugincaps.CollectionContact{}}
	notices, err := s.financeRepo.CollectionNotices(ctx, resolved.TenantID, resolved.CompanyID, []string{customerID}, noticeHistory, false)
	if err != nil {
		return nil, err
	}
	for _, notice := range notices {
		if s.authz != nil {
			shown := s.authz.StripReadRestrictedFields(ctx, "Customer", map[string]any{"email": notice.ToEmail})
			notice.ToEmail = crud.Stringify(shown["email"])
		}
		out.Notices = append(out.Notices, notice)
	}
	port, ok, err := s.collectionContacts(ctx)
	if err != nil || !ok {
		return out, err
	}
	contacts, err := port.CollectionContacts(ctx, resolved.TenantID, resolved.CompanyID, []string{customerID}, noticeHistory)
	if err != nil {
		return nil, err
	}
	out.Contacts = append(out.Contacts, contacts...)
	return out, nil
}

// CollectionActivity is the last reminder that went to each customer and the
// last contact with them.
func (s *DefaultService) CollectionActivity(ctx context.Context, tenantID, companyID string, customerIDs []string) (map[string]plugincaps.CollectionActivity, error) {
	notices, err := s.financeRepo.CollectionNotices(ctx, tenantID, companyID, customerIDs, 1, true)
	if err != nil {
		return nil, err
	}
	out := make(map[string]plugincaps.CollectionActivity, len(notices))
	for _, n := range notices {
		at := n.CreatedAt
		if n.SentAt != nil {
			at = *n.SentAt
		}
		out[n.CustomerID] = plugincaps.CollectionActivity{Notice: &plugincaps.CollectionNotice{Stage: n.Stage, Automatic: n.Automatic, At: at}}
	}
	port, ok, err := s.collectionContacts(ctx)
	if err != nil || !ok {
		return out, err
	}
	contacts, err := port.CollectionContacts(ctx, tenantID, companyID, customerIDs, 1)
	if err != nil {
		return nil, err
	}
	for i := range contacts {
		activity := out[contacts[i].CustomerID]
		activity.Contact = &contacts[i]
		out[contacts[i].CustomerID] = activity
	}
	return out, nil
}

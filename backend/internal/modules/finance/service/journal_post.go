package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// halfMinor is the smallest amount that rounds to one minor unit of a
// currency with the given decimals.
func halfMinor(decimals int) float64 {
	return 0.5 / math.Pow10(decimals)
}

// ledgerMinor is a ledger amount in whole minor units of a currency with the
// given decimals; ok is false when the amount is not a whole number of them
// (the ledger holds whole minor units of the company currency only).
func ledgerMinor(amount float64, decimals int) (minor int64, ok bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || decimals < 0 || decimals > money.MaxDecimals {
		return 0, false
	}
	scaled := amount * math.Pow10(decimals)
	rounded := math.Round(scaled)
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) || rounded < float64(math.MinInt64) || rounded >= -float64(math.MinInt64) {
		return 0, false
	}
	tolerance := math.Max(1e-6, 2*math.Abs(math.Nextafter(scaled, math.Inf(1))-scaled))
	return int64(rounded), math.Abs(scaled-rounded) < tolerance
}

// ledgerDecimals are the decimals of the company base currency, which every
// ledger amount is a whole number of minor units of.
func (s *DefaultService) ledgerDecimals(ctx context.Context, tenantID, companyID string) (int, error) {
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	return money.Decimals(base), nil
}

// journalStatusPosts reports whether a journal in this status belongs in the
// ledger (its lines count in balances and statements).
func journalStatusPosts(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "posted")
}

// verifyLedgerEntriesBalanced rejects a posting whose lines are not whole
// minor units of the company currency (decimals), do not balance exactly or
// carry no value on one side. It sets each line to its exact minor units, so
// what is stored is what was checked.
func verifyLedgerEntriesBalanced(entries []types.TransactionLedger, decimals int) error {
	if len(entries) == 0 {
		return apperr.Validation("journal entries are required when posting")
	}
	var debit, credit int64
	for i := range entries {
		e := &entries[i]
		if e.Debit < 0 || e.Credit < 0 || math.IsNaN(e.Debit) || math.IsNaN(e.Credit) ||
			math.IsInf(e.Debit, 0) || math.IsInf(e.Credit, 0) {
			return apperr.Validation("debit/credit amounts must be finite and non-negative")
		}
		if strings.TrimSpace(e.AccountID) == "" {
			return apperr.Validation("every journal line needs an account")
		}
		if e.Debit > 0 && e.Credit > 0 {
			return apperr.Validation("a journal line is a debit or a credit, not both")
		}
		d, dOK := ledgerMinor(e.Debit, decimals)
		c, cOK := ledgerMinor(e.Credit, decimals)
		if !dOK || !cOK {
			return apperr.Validation(fmt.Sprintf("journal amounts are whole minor units of the company currency: %v/%v on account %s", e.Debit, e.Credit, e.AccountID))
		}
		e.Debit, e.Credit = money.FromMinor(d, decimals), money.FromMinor(c, decimals)
		if d > math.MaxInt64-debit || c > math.MaxInt64-credit {
			return apperr.Validation("journal totals exceed the supported minor-unit range")
		}
		debit += d
		credit += c
	}
	if debit != credit {
		return apperr.Validation(fmt.Sprintf("journal is not balanced: total debit %v != total credit %v",
			money.FromMinor(debit, decimals), money.FromMinor(credit, decimals)))
	}
	if debit <= 0 {
		return apperr.Validation("posted journal must have positive totals on both sides")
	}
	if !validate.NumericFitsScale(money.FromMinor(debit, decimals), 10, 4) {
		return apperr.Validation("journal totals must fit numeric(14,4)")
	}
	return nil
}

// journalPostingDate is the accounting date a journal is posted on.
func journalPostingDate(journal *types.Journal) time.Time {
	if journal.JournalDate != nil && !journal.JournalDate.IsZero() {
		return *journal.JournalDate
	}
	if !journal.CreatedAt.IsZero() {
		return journal.CreatedAt
	}
	return time.Now()
}

// accountingDay preserves an explicit date-only value and converts an instant
// to the company's calendar day. The result is midnight UTC.
func (s *DefaultService) accountingDay(ctx context.Context, companyID string, t time.Time, explicitDate bool) time.Time {
	return accountingDayAt(t, explicitDate, func() *time.Location { return s.companyLocation(ctx, companyID) })
}

func accountingDayAt(t time.Time, explicitDate bool, location func() *time.Location) time.Time {
	u := t.UTC()
	if explicitDate && u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 && u.Nanosecond() == 0 {
		return u
	}
	return localAccountingDay(t, location())
}

func localAccountingDay(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := t.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// companyLocation is the company's timezone (UTC when unset or unknown).
func (s *DefaultService) companyLocation(ctx context.Context, companyID string) *time.Location {
	if s.Repo() == nil || strings.TrimSpace(companyID) == "" {
		return time.UTC
	}
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	loc, err := time.LoadLocation(strings.TrimSpace(crud.Stringify(company["timezone"])))
	if err != nil {
		return time.UTC
	}
	return loc
}

// persistJournal is the single write path for journals with ledger lines.
// Every posting — auto (invoice, payment, void, document, match) or manual —
// goes through it, so the fiscal-period lock and the balance check cannot be
// skipped by any one caller. Must run inside the posting transaction.
func (s *DefaultService) persistJournal(ctx context.Context, journal *types.Journal, entries []types.TransactionLedger) error {
	if journalStatusPosts(journal.Status) && strings.TrimSpace(journal.DedupeKey) != "" {
		existing, err := s.postedJournalByDedupeKey(ctx, journal.TenantID, journal.CompanyID, journal.DedupeKey)
		if err != nil {
			return err
		}
		if existing != nil {
			journal.ID = existing.ID
			return nil
		}
	}
	explicitDate := journal.JournalDate != nil && !journal.JournalDate.IsZero()
	date := s.accountingDay(ctx, journal.CompanyID, journalPostingDate(journal), explicitDate)
	journal.JournalDate = &date
	if !journalStatusPosts(journal.Status) {
		// A draft keeps its lines only in `entries`; ledger lines are written
		// when it is posted, from the entries as they are then. Lines written
		// at draft time went stale when the draft was edited, and posting
		// skipped rewriting them.
		if err := s.financeRepo.CreateJournalWithEntries(ctx, journal, nil); err != nil {
			return err
		}
		return s.announceJournal(ctx, journal)
	}
	decimals, err := s.ledgerDecimals(ctx, journal.TenantID, journal.CompanyID)
	if err != nil {
		return err
	}
	if err := verifyLedgerEntriesBalanced(entries, decimals); err != nil {
		return err
	}
	if err := s.validatePostingPeriodOpen(ctx, journal.TenantID, journal.CompanyID, date); err != nil {
		return err
	}
	for i := range entries {
		applyLedgerEntrySide(&entries[i])
		if entries[i].Status == "" {
			entries[i].Status = journal.Status
		}
	}
	// Every posted journal names who posted it: the user whose invoice,
	// payment, expense or void wrote it ("" for a scheduled job).
	if journal.PostedBy == "" {
		journal.PostedBy = tenant.FromContext(ctx).UserID
	}
	if entries, err = s.stampCostCenters(ctx, journal, entries); err != nil {
		return err
	}
	if err := s.fillJournalEntriesFromLedger(ctx, journal, entries); err != nil {
		return err
	}
	if err := s.financeRepo.CreateJournalWithEntries(ctx, journal, entries); err != nil {
		return err
	}
	return s.announceJournal(ctx, journal)
}

// fillJournalEntriesFromLedger writes a posted journal's lines into its
// entries document when the posting path built only ledger lines (payments,
// invoices, expenses, reversals), so the journal and general ledger pages show
// its accounts like any other journal.
func (s *DefaultService) fillJournalEntriesFromLedger(ctx context.Context, journal *types.Journal, entries []types.TransactionLedger) error {
	if len(entries) == 0 {
		return nil
	}
	if trimmed := strings.TrimSpace(string(journal.Entries)); trimmed != "" && trimmed != "null" && trimmed != "[]" {
		return nil
	}
	refs := make([]plugincaps.EntityRef, len(entries))
	for i, e := range entries {
		refs[i] = plugincaps.EntityRef{Entity: "Account", ID: e.AccountID}
	}
	accounts, err := plugincaps.GetEach(ctx, s.Repo(), refs)
	if err != nil {
		return fmt.Errorf("load journal line accounts: %w", err)
	}
	lines := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		account := accounts[plugincaps.EntityRef{Entity: "Account", ID: e.AccountID}]
		name := e.AccountName
		if name == "" {
			name = crud.Stringify(account["account_name"])
		}
		line := map[string]any{
			"account_id":   e.AccountID,
			"account_code": crud.Stringify(account["account_code"]),
			"account_name": name,
			"debit":        e.Debit,
			"credit":       e.Credit,
		}
		if e.Notes != "" {
			line["notes"] = e.Notes
		}
		if e.CostCenterID != "" {
			line["cost_center_id"] = e.CostCenterID
		}
		lines = append(lines, line)
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		return fmt.Errorf("marshal journal entries: %w", err)
	}
	journal.Entries = raw
	return nil
}

func (s *DefaultService) postedJournalByDedupeKey(ctx context.Context, tenantID, companyID, key string) (*types.Journal, error) {
	existing, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, key)
	if err != nil {
		return nil, fmt.Errorf("check journal dedupe key: %w", err)
	}
	if existing != nil && !journalStatusPosts(existing.Status) {
		return nil, apperr.Conflict("journal dedupe key belongs to a journal that is not posted")
	}
	return existing, nil
}

// validateJournalAccounts checks that every line posts to an existing, active
// chart-of-accounts row of the caller's company. Client- and caller-supplied
// account ids are free text in transaction_ledgers; a typo or another
// company's id would otherwise post and drop out of every statement.
func (s *DefaultService) validateJournalAccounts(ctx context.Context, tenantID, companyID string, entries []types.TransactionLedger) error {
	ids := make([]string, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		id := strings.TrimSpace(e.AccountID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	byID := make(map[string]map[string]any, len(ids))
	for start := 0; start < len(ids); start += pagination.InternalScanBatch {
		batch := ids[start:min(start+pagination.InternalScanBatch, len(ids))]
		filters := map[string]any{
			"id":        map[string]any{"$in": batch},
			"tenant_id": tenantID,
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, _, err := s.Repo().List(ctx, "Account", filters, int32(len(batch)), 0)
		if err != nil {
			return fmt.Errorf("load journal accounts: %w", err)
		}
		for _, acc := range rows {
			byID[strings.TrimSpace(crud.Stringify(acc["id"]))] = acc
		}
	}
	for _, id := range ids {
		acc := byID[id]
		if acc == nil {
			return apperr.Validation(fmt.Sprintf("account %s does not exist", id))
		}
		if t := crud.Stringify(acc["tenant_id"]); t != "" && t != tenantID {
			return apperr.Validation(fmt.Sprintf("account %s does not exist", id))
		}
		if c := crud.Stringify(acc["company_id"]); c != "" && companyID != "" && c != companyID {
			return apperr.Validation(fmt.Sprintf("account %s does not exist", id))
		}
		if v, ok := acc["is_active"]; ok && v != nil && !conv.ToBool(v) {
			return apperr.Validation(fmt.Sprintf("account %s is inactive", id))
		}
		if st := strings.ToLower(strings.TrimSpace(crud.Stringify(acc["status"]))); st == "inactive" {
			return apperr.Validation(fmt.Sprintf("account %s is inactive", id))
		}
	}
	return nil
}

// journalLinesFromEntries parses a journal's stored `entries` (JSON array,
// JSON string or decoded slice) into ledger lines.
func journalLinesFromEntries(raw any) ([]types.TransactionLedger, error) {
	var items []map[string]any
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		if err := json.Unmarshal([]byte(v), &items); err != nil {
			return nil, apperr.BadRequest("entries must be a JSON array")
		}
	case json.RawMessage:
		if len(v) == 0 {
			return nil, nil
		}
		if err := json.Unmarshal(v, &items); err != nil {
			return nil, apperr.BadRequest("entries must be a JSON array")
		}
	case []byte:
		if len(v) == 0 {
			return nil, nil
		}
		if err := json.Unmarshal(v, &items); err != nil {
			return nil, apperr.BadRequest("entries must be a JSON array")
		}
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, apperr.BadRequest("entries must be a JSON array")
		}
		if err := json.Unmarshal(b, &items); err != nil {
			return nil, apperr.BadRequest("entries must be a JSON array")
		}
	}
	out := make([]types.TransactionLedger, 0, len(items))
	for _, it := range items {
		debit, credit := 0.0, 0.0
		if it["debit"] != nil {
			var valid bool
			debit, valid = conv.AsFloat64(it["debit"])
			if !valid {
				return nil, apperr.Validation("debit amount must be a finite number")
			}
		}
		if it["credit"] != nil {
			var valid bool
			credit, valid = conv.AsFloat64(it["credit"])
			if !valid {
				return nil, apperr.Validation("credit amount must be a finite number")
			}
		}
		if debit < 0 || credit < 0 {
			return nil, apperr.Validation("debit/credit amounts must be non-negative")
		}
		if debit > 0 && credit > 0 {
			return nil, apperr.Validation("each line must not have both debit and credit")
		}
		if debit == 0 && credit == 0 {
			return nil, apperr.Validation("each line must have a debit or credit amount")
		}
		line := types.TransactionLedger{
			TransactionType: "journal_line",
			AccountID:       strings.TrimSpace(crud.Stringify(it["account_id"])),
			AccountName:     crud.Stringify(it["account_name"]),
			AccountType:     strings.TrimSpace(crud.Stringify(it["account_type"])),
			Debit:           debit,
			Credit:          credit,
			Notes:           firstNonEmptyString(crud.Stringify(it["notes"]), crud.Stringify(it["description"])),
			CostCenterID:    strings.TrimSpace(crud.Stringify(it["cost_center_id"])),
		}
		if line.AccountID == "" {
			return nil, apperr.Validation("account_id is required for each journal line")
		}
		applyLedgerEntrySide(&line)
		out = append(out, line)
	}
	return out, nil
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// parseJournalDate reads a journal/document date (RFC3339, date-only or a
// time value). Zero when absent or unparseable.
func parseJournalDate(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t
	case *time.Time:
		if t != nil {
			return *t
		}
		return time.Time{}
	}
	s := strings.TrimSpace(crud.Stringify(v))
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t
	}
	return time.Time{}
}

func dateValueProvided(v any) bool {
	if v == nil {
		return false
	}
	switch value := v.(type) {
	case string:
		return strings.TrimSpace(value) != ""
	case *time.Time:
		return value != nil
	}
	return true
}

// stampLedgerLines stamps ids, scope and journal reference onto lines built for
// a journal.
func stampLedgerLines(entries []types.TransactionLedger, journal *types.Journal) {
	for i := range entries {
		entries[i].BaseModel = types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  journal.TenantID,
			CompanyID: journal.CompanyID,
			CreatedAt: journal.CreatedAt,
			UpdatedAt: journal.CreatedAt,
		}
		entries[i].ReferenceType = "journal"
		entries[i].ReferenceID = journal.ID
		if entries[i].ReferenceNumber == "" {
			entries[i].ReferenceNumber = journal.ReferenceNumber
		}
	}
}

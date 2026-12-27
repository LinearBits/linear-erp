package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A company that kept its books elsewhere starts here from the balances it
// had on one day, its cutover date: a trial balance, and the open customer
// invoices and supplier bills behind its receivables and payables. They are
// prepared in a draft, checked, and posted together (opening_balances_post).

const openingBalanceEntity = "OpeningBalance"

const (
	maxOpeningLines     = 2000
	maxOpeningDocuments = 2000
)

// GetOpeningBalances is the company's opening balances: its draft with what
// posting would do and what stops it, the posted set, or none yet.
func (s *DefaultService) GetOpeningBalances(ctx context.Context, _ struct{}) (*types.OpeningBalances, error) {
	ctx = s.ContextWithOp(ctx, "GetOpeningBalances")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	return s.openingBalances(ctx, resolved)
}

func (s *DefaultService) openingBalances(ctx context.Context, resolved tenant.ResolvedScope) (*types.OpeningBalances, error) {
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.OpeningBalances{Status: "none", Lines: []types.OpeningLine{}, Documents: []types.OpeningDocument{}, Currency: base}
	// The newest set comes first.
	reversed, _, err := s.Repo().List(ctx, openingBalanceEntity, map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "status": "reversed",
		"__fields":     []string{"id", "cutover_date", "reversed_at", "reverse_reason"},
		"__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("load reversed opening balances: %w", err)
	}
	if len(reversed) > 0 {
		out.Reversed = &types.OpeningReversal{
			CutoverDate: conv.ToTime(reversed[0]["cutover_date"]).Format(time.DateOnly),
			ReversedAt:  conv.ToTime(reversed[0]["reversed_at"]).UTC().Format(time.RFC3339),
			Reason:      crud.Stringify(reversed[0]["reverse_reason"]),
		}
	}
	row, err := s.liveOpeningBalance(ctx, resolved, false)
	if err != nil || row == nil {
		return out, err
	}
	if err := readOpeningBalance(row, out); err != nil {
		return nil, err
	}
	plan, err := s.planOpeningBalances(ctx, resolved, out)
	if err != nil {
		return nil, err
	}
	out.Lines, out.Documents = plan.lines, plan.documents
	if out.Status == "draft" {
		out.Check = &plan.check
	}
	return out, nil
}

// liveOpeningBalance is the company's draft or posted set, nil when it has
// none; lock takes its row for the transaction.
func (s *DefaultService) liveOpeningBalance(ctx context.Context, resolved tenant.ResolvedScope, lock bool) (map[string]any, error) {
	list := s.Repo().List
	if lock {
		list = s.Repo().ListForUpdate
	}
	rows, _, err := list(ctx, openingBalanceEntity, map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"status": map[string]any{"$in": []string{"draft", "posted"}}, "__full_row": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("load opening balances: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

func readOpeningBalance(row map[string]any, out *types.OpeningBalances) error {
	out.ID, out.Status = crud.Stringify(row["id"]), lowerStatus(row["status"])
	out.CutoverDate = conv.ToTime(row["cutover_date"]).Format(time.DateOnly)
	out.Revision = conv.ToInt(row["revision"])
	out.JournalID = crud.Stringify(row["journal_id"])
	if at := conv.ToTime(row["posted_at"]); !at.IsZero() {
		out.PostedAt = at.UTC().Format(time.RFC3339)
	}
	if err := decodeOpeningRows(row["lines"], &out.Lines); err != nil {
		return err
	}
	return decodeOpeningRows(row["documents"], &out.Documents)
}

func decodeOpeningRows(raw, out any) error {
	encoded, ok := raw.([]byte)
	if text, isText := raw.(string); isText {
		encoded, ok = []byte(text), true
	}
	if !ok {
		var err error
		if encoded, err = json.Marshal(raw); err != nil {
			return fmt.Errorf("read opening balances: %w", err)
		}
	}
	if err := json.Unmarshal(encoded, out); err != nil {
		return fmt.Errorf("read opening balances: %w", err)
	}
	return nil
}

// SaveOpeningBalances replaces the company's draft with the given lines and
// documents, matching the ones that only name an account, customer or
// supplier. A draft is saved however incomplete it is: what is still wrong
// comes back in its check.
func (s *DefaultService) SaveOpeningBalances(ctx context.Context, req types.SaveOpeningBalancesRequest) (*types.OpeningBalances, error) {
	ctx = s.ContextWithOp(ctx, "SaveOpeningBalances")
	cutover, err := time.Parse(time.DateOnly, strings.TrimSpace(req.CutoverDate))
	if err != nil {
		return nil, apperr.Validation("Enter the cutover date.")
	}
	switch {
	case len(req.Lines) > maxOpeningLines:
		return nil, apperr.Validation(fmt.Sprintf("A trial balance can have at most %d lines.", maxOpeningLines))
	case len(req.Documents) > maxOpeningDocuments:
		return nil, apperr.Validation(fmt.Sprintf("At most %d open invoices and bills fit in one set of opening balances.", maxOpeningDocuments))
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	lines, err := cleanOpeningLines(req.Lines)
	if err != nil {
		return nil, err
	}
	documents, err := cleanOpeningDocuments(req.Documents)
	if err != nil {
		return nil, err
	}
	if err := s.matchOpeningAccounts(ctx, resolved, lines); err != nil {
		return nil, err
	}
	if err := s.matchOpeningParties(ctx, resolved, documents); err != nil {
		return nil, err
	}
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := s.liveOpeningBalance(txCtx, resolved, true)
		if err != nil {
			return err
		}
		fields := map[string]any{"cutover_date": cutover.Format(time.DateOnly), "lines": lines, "documents": documents}
		if row == nil {
			if req.Revision != 0 {
				return errOpeningBalancesChanged
			}
			fields["tenant_id"], fields["company_id"] = resolved.TenantID, resolved.CompanyID
			fields["status"], fields["revision"] = "draft", 1
			fields["created_by_id"] = conv.NullIfEmpty(tenant.FromContext(txCtx).UserID)
			created, err := s.Repo().Create(txCtx, openingBalanceEntity, fields)
			if err != nil {
				return err
			}
			return crud.PublishCreated(txCtx, openingBalanceEntity, crud.Stringify(created["id"]), created)
		}
		if lowerStatus(row["status"]) != "draft" {
			return apperr.Conflict("The opening balances are posted. Take them back to change them.")
		}
		if conv.ToInt(row["revision"]) != req.Revision {
			return errOpeningBalancesChanged
		}
		fields["revision"] = req.Revision + 1
		id := crud.Stringify(row["id"])
		saved, err := s.Repo().Update(txCtx, openingBalanceEntity, id, fields)
		if err != nil {
			return err
		}
		return crud.PublishUpdated(txCtx, openingBalanceEntity, id, row, saved)
	})
	if err != nil {
		if pgerr.IsUniqueViolationOf(err, "opening_balances_one_live_per_company_uidx") {
			return nil, errOpeningBalancesChanged
		}
		return nil, err
	}
	return s.openingBalances(ctx, resolved)
}

var errOpeningFieldsFixed = apperr.Conflict("opening invoices and bills are made by posting the opening balances")

var errOpeningBalancesChanged = apperr.Conflict("Someone else changed the opening balances. Reload the page to see their version.")

// DiscardOpeningBalances gives up the company's draft.
func (s *DefaultService) DiscardOpeningBalances(ctx context.Context, req types.DiscardOpeningBalancesRequest) (*types.OpeningBalances, error) {
	ctx = s.ContextWithOp(ctx, "DiscardOpeningBalances")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := s.liveOpeningBalance(txCtx, resolved, true)
		if err != nil {
			return err
		}
		id := strings.TrimSpace(req.ID)
		if row == nil || crud.Stringify(row["id"]) != id {
			return apperr.NotFound(openingBalanceEntity, id)
		}
		if lowerStatus(row["status"]) != "draft" {
			return apperr.Conflict("The opening balances are posted. Take them back instead.")
		}
		discarded, err := s.Repo().Update(txCtx, openingBalanceEntity, id, map[string]any{"status": "discarded"})
		if err != nil {
			return fmt.Errorf("discard opening balances: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, openingBalanceEntity, id, row, discarded); err != nil {
			return err
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, openingBalanceEntity, id, "discard",
			map[string]any{"cutover_date": conv.ToTime(row["cutover_date"]).Format(time.DateOnly)})
	})
	if err != nil {
		return nil, err
	}
	return s.openingBalances(ctx, resolved)
}

func cleanOpeningLines(in []types.OpeningLine) ([]types.OpeningLine, error) {
	out := make([]types.OpeningLine, 0, len(in))
	for _, l := range in {
		l.AccountID, l.Label = strings.TrimSpace(l.AccountID), strings.TrimSpace(l.Label)
		l.AccountCode, l.AccountName = "", ""
		if l.AccountID == "" && l.Label == "" && l.Debit == 0 && l.Credit == 0 {
			continue
		}
		if l.Debit < 0 || l.Credit < 0 || math.IsInf(l.Debit, 0) || math.IsInf(l.Credit, 0) {
			return nil, apperr.Validation("A trial balance line has a debit or a credit, never a negative amount.")
		}
		if l.Debit != 0 && l.Credit != 0 {
			return nil, apperr.Validation("A trial balance line has a debit or a credit, not both.")
		}
		out = append(out, l)
	}
	return out, nil
}

func cleanOpeningDocuments(in []types.OpeningDocument) ([]types.OpeningDocument, error) {
	out := make([]types.OpeningDocument, 0, len(in))
	for _, d := range in {
		for _, field := range []*string{&d.PartyID, &d.Label, &d.Number, &d.Date, &d.DueDate} {
			*field = strings.TrimSpace(*field)
		}
		d.PartyName, d.Currency = "", normalizeCurrencyCode(d.Currency)
		if d.PartyID == "" && d.Label == "" && d.Number == "" && d.Amount == 0 {
			continue
		}
		if d.Side != types.SideReceivable && d.Side != types.SidePayable {
			return nil, apperr.Validation("side must be receivable or payable")
		}
		if d.Kind == "" {
			d.Kind = types.OpeningInvoice
		}
		if d.Kind != types.OpeningInvoice && d.Kind != types.OpeningCredit {
			return nil, apperr.Validation("kind must be invoice or credit")
		}
		if d.Amount < 0 || d.Rate < 0 || math.IsInf(d.Amount, 0) || math.IsInf(d.Rate, 0) {
			return nil, apperr.Validation("Amounts and rates cannot be negative. Enter what you owe back as a credit.")
		}
		out = append(out, d)
	}
	return out, nil
}

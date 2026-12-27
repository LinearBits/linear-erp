package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DocumentDeposits lists what a document's deposits hold and what became of
// them.
func (s *DefaultService) DocumentDeposits(ctx context.Context, owner plugincaps.DepositOwner) (*plugincaps.DocumentDeposits, error) {
	owner, err := validDepositOwner(owner)
	if err != nil {
		return nil, err
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return nil, err
	}
	deposits, err := s.depositsOf(ctx, d, owner, false)
	if err != nil {
		return nil, err
	}
	names, err := s.depositNames(ctx, deposits)
	if err != nil {
		return nil, err
	}
	out := &plugincaps.DocumentDeposits{Deposits: make([]plugincaps.Deposit, 0, len(deposits)), Held: heldTotal(deposits, d)}
	for _, h := range deposits {
		out.Deposits = append(out.Deposits, publicDeposit(h, names))
	}
	out.AwaitingRefund, err = s.depositRefundsAwaiting(ctx, d, owner, "")
	return out, err
}

// depositNames are the numbers and names a deposit's uses are shown by.
type depositNames struct {
	invoices, refunds, accounts map[string]string
}

func (s *DefaultService) depositNames(ctx context.Context, deposits []*heldDeposit) (depositNames, error) {
	var names depositNames
	wanted := map[string][]string{}
	add := func(entity, id string) {
		if id != "" && !slices.Contains(wanted[entity], id) {
			wanted[entity] = append(wanted[entity], id)
		}
	}
	for _, h := range deposits {
		for _, u := range h.uses {
			if !u.Voided {
				add("Invoice", u.InvoiceID)
				add("Payment", u.RefundID)
				add("Account", u.AccountID)
			}
		}
	}
	read := func(entity, field string) (map[string]string, error) {
		ids := wanted[entity]
		if len(ids) == 0 {
			return nil, nil
		}
		rows, _, err := s.Repo().List(ctx, entity, map[string]any{
			"id": map[string]any{"$in": ids}, "__fields": []string{"id", field}, "__skip_total": true,
		}, int32(len(ids)), 0)
		if err != nil {
			return nil, fmt.Errorf("deposit references: %w", err)
		}
		out := make(map[string]string, len(rows))
		for _, row := range rows {
			out[crud.Stringify(row["id"])] = crud.Stringify(row[field])
		}
		return out, nil
	}
	var err error
	if names.invoices, err = read("Invoice", "invoice_number"); err != nil {
		return names, err
	}
	if names.refunds, err = read("Payment", "payment_number"); err != nil {
		return names, err
	}
	names.accounts, err = read("Account", "account_name")
	return names, err
}

func publicDeposit(h *heldDeposit, names depositNames) plugincaps.Deposit {
	raw := decodeRefundRawPayload(h.row["raw_payload"])
	out := plugincaps.Deposit{
		ID: h.id, Number: h.number, Status: "held", PaidOn: h.day.Format(time.DateOnly),
		PaymentMethod: crud.Stringify(h.row["payment_method"]), Reference: crud.Stringify(h.row["reference_number"]),
		RegisterID: crud.Stringify(raw["register_id"]), Amount: h.amount, TaxAmount: h.tax, Held: h.held,
		Uses: []plugincaps.DepositUse{}, RequestKey: crud.Stringify(raw["idempotency_key"]),
	}
	switch {
	case !h.live():
		out.Status = "voided"
	case h.held <= 0:
		out.Status = "used"
	}
	for _, u := range h.uses {
		if u.Voided {
			continue
		}
		out.Uses = append(out.Uses, plugincaps.DepositUse{
			ID: u.ID, Kind: u.Kind, Amount: u.Amount, Day: u.UsedOn.Format(time.DateOnly),
			InvoiceID: u.InvoiceID, InvoiceNumber: names.invoices[u.InvoiceID],
			RefundID: u.RefundID, RefundNumber: names.refunds[u.RefundID], SaleID: u.SaleID,
			AccountID: u.AccountID, AccountName: names.accounts[u.AccountID], Reason: u.Reason,
			RequestKey: strings.TrimSuffix(u.IdempotencyKey, ":"+h.id),
		})
	}
	return out
}

// MoveDeposits carries the deposits of a document over to the one it became.
func (s *DefaultService) MoveDeposits(ctx context.Context, from, to plugincaps.DepositOwner) error {
	from, err := validDepositOwner(from)
	if err != nil {
		return err
	}
	if to, err = validDepositOwner(to); err != nil {
		return err
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	moving, _, err := s.payments.Repo().List(ctx, "Payment", map[string]any{
		"tenant_id": d.tenantID, "company_id": d.companyID, "reference_type": from.Type, "reference_id": from.ID,
		"payment_type": map[string]any{"$in": []string{types.PaymentTypeCustomerDeposit, types.PaymentTypeDepositRefund}},
		"__skip_total": true, "__full_row": true,
	}, 500, 0)
	if err != nil {
		return fmt.Errorf("list deposits to move: %w", err)
	}
	if err := s.financeRepo.MoveDeposits(ctx, d.tenantID, d.companyID, from.Type, from.ID, to.Type, to.ID, to.Number); err != nil {
		return fmt.Errorf("move deposits: %w", err)
	}
	for _, deposit := range moving {
		if err := s.announce(ctx, "Payment", crud.Stringify(deposit["id"]), "", deposit, nil); err != nil {
			return err
		}
	}
	if to.Type == plugincaps.DepositForSalesOrder {
		return s.syncOrderPaymentStatus(ctx, d.tenantID, d.companyID, to.ID, true)
	}
	return nil
}

// DocumentsMoney is where each of the documents of one type stands, by id.
func (s *DefaultService) DocumentsMoney(ctx context.Context, docType string, ids []string) (map[string]plugincaps.DocumentMoney, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.financeRepo.DocumentsMoney(ctx, d.tenantID, d.companyID, docType, ids)
	if err != nil {
		return nil, fmt.Errorf("deposits of documents: %w", err)
	}
	for id, m := range out {
		out[id] = plugincaps.DocumentMoney{Held: d.round(m.Held), Settled: d.round(m.Settled)}
	}
	return out, nil
}

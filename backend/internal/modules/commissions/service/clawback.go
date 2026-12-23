package service

import (
	"sort"
	"strings"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

type commissionClawback struct {
	SourceEntryID string
	EmployeeID    string
	SaleID        string
	Amount        float64 // signed; normally negative
}

type saleVoidPlan struct {
	voidIDs   []string
	clawbacks []commissionClawback
}

type entryView struct {
	ID            string
	Type          string
	Status        string
	EmployeeID    string
	SaleID        string
	SourceEntryID string
	ReturnID      string
	InvoiceID     string
	CreditNoteID  string
	EarnOn        string
	PayrollItemID string
	Amount        float64
	Base          float64
}

// Settled reports an entry that reached the employee, or that a payslip is to
// pay: it is corrected by another entry, never undone.
func (e entryView) Settled() bool { return e.Status == "paid" || e.PayrollItemID != "" }

func viewEntry(row map[string]any) (entryView, bool) {
	e := entryView{
		ID:            strings.TrimSpace(conv.AsString(row["id"])),
		Type:          strings.ToLower(strings.TrimSpace(conv.AsString(row["entry_type"]))),
		Status:        strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))),
		EmployeeID:    strings.TrimSpace(conv.AsString(row["employee_id"])),
		SaleID:        strings.TrimSpace(conv.AsString(row["sale_id"])),
		SourceEntryID: strings.TrimSpace(conv.AsString(row["source_entry_id"])),
		ReturnID:      strings.TrimSpace(conv.AsString(row["return_id"])),
		InvoiceID:     strings.TrimSpace(conv.AsString(row["invoice_id"])),
		CreditNoteID:  strings.TrimSpace(conv.AsString(row["credit_note_id"])),
		EarnOn:        strings.TrimSpace(conv.AsString(row["earn_on"])),
		PayrollItemID: strings.TrimSpace(conv.AsString(row["payroll_item_id"])),
		Amount:        conv.ToFloat64(row["commission_amount"]),
		Base:          conv.ToFloat64(row["commission_base"]),
	}
	if e.ID == "" || strings.TrimSpace(conv.AsString(row["deleted_at"])) != "" || e.Status == "voided" {
		return e, false
	}
	return e, true
}

// planSaleVoid voids every unpaid system entry of a voided sale and, for each
// sale entry, books a clawback of whatever was already paid out net of paid
// return clawbacks (rounded to the currency's decimals). Paid rows are never
// rewritten. Manual adjustments are left for a human to resolve.
func planSaleVoid(rows []map[string]any, decimals int) saleVoidPlan {
	var plan saleVoidPlan
	primaries := make([]entryView, 0, len(rows))
	netPaid := make(map[string]float64)
	hasVoidClawback := make(map[string]bool)
	for _, row := range rows {
		e, ok := viewEntry(row)
		if !ok {
			continue
		}
		switch e.Type {
		case commissionstypes.EntryTypeSale:
			primaries = append(primaries, e)
			if e.Settled() {
				netPaid[e.ID] += e.Amount
			} else {
				plan.voidIDs = append(plan.voidIDs, e.ID)
			}
		case commissionstypes.EntryTypeReturnClawback:
			if e.Settled() {
				netPaid[e.SourceEntryID] += e.Amount
			} else {
				plan.voidIDs = append(plan.voidIDs, e.ID)
			}
		case commissionstypes.EntryTypeVoidClawback:
			hasVoidClawback[e.SourceEntryID] = true
		}
	}
	for _, p := range primaries {
		amount := money.Round(netPaid[p.ID], decimals)
		if amount == 0 || hasVoidClawback[p.ID] {
			continue
		}
		plan.clawbacks = append(plan.clawbacks, commissionClawback{
			SourceEntryID: p.ID,
			EmployeeID:    p.EmployeeID,
			SaleID:        p.SaleID,
			Amount:        -amount,
		})
	}
	sort.Strings(plan.voidIDs)
	return plan
}

// planReturnClawbacks books, per sale entry, a negative adjustment pro-rata to
// the returned net amount over the entry's commission_base. Cumulative
// clawbacks never exceed the original commission, and a return already clawed
// back for an entry is skipped.
func planReturnClawbacks(
	rows []map[string]any,
	returnID string,
	returnNet float64,
	decimals int,
) []commissionClawback {
	if returnNet <= 0 {
		return nil
	}
	var primaries []entryView
	clawed := make(map[string]float64)
	done := make(map[string]bool)
	for _, row := range rows {
		e, ok := viewEntry(row)
		if !ok {
			continue
		}
		switch e.Type {
		case commissionstypes.EntryTypeSale:
			if e.Amount > 0 {
				primaries = append(primaries, e)
			}
		case commissionstypes.EntryTypeReturnClawback:
			clawed[e.SourceEntryID] += e.Amount
			if e.ReturnID == returnID {
				done[e.SourceEntryID] = true
			}
		case commissionstypes.EntryTypeVoidClawback:
			// The sale was voided; nothing left to claw back.
			done[e.SourceEntryID] = true
		}
	}
	var out []commissionClawback
	for _, p := range primaries {
		if done[p.ID] || p.Base <= 0 {
			continue
		}
		ratio := returnNet / p.Base
		if ratio > 1 {
			ratio = 1
		}
		amount := money.Round(p.Amount*ratio, decimals)
		remaining := money.Round(p.Amount+clawed[p.ID], decimals)
		if amount > remaining {
			amount = remaining
		}
		if amount <= 0 {
			continue
		}
		out = append(out, commissionClawback{
			SourceEntryID: p.ID,
			EmployeeID:    p.EmployeeID,
			SaleID:        p.SaleID,
			Amount:        -amount,
		})
	}
	return out
}

// returnNetAmount is the pre-tax value of a return (its subtotal).
func returnNetAmount(ret map[string]any) float64 {
	return conv.ToFloat64(ret["subtotal"])
}

package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// askingBudget is a budget that every order goes past, under a rule by which
// an administrator has to let it.
type askingBudget struct {
	plugincaps.BudgetingPort
	reqs   []plugincaps.BudgetCheckRequest
	within bool
}

func (b *askingBudget) CheckBudget(ctx context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	b.reqs = append(b.reqs, req)
	if b.within {
		return plugincaps.BudgetCheckResult{Checked: true}, nil
	}
	out := plugincaps.BudgetCheckResult{OverBudget: true, Warnings: []string{"Budget \"Stock\" is used up"}}
	if out.NeedsApproval = !req.Approved && tenant.FromContext(ctx).Role != approvalchain.RoleCompanyAdmin; out.NeedsApproval && !req.MayWait {
		return out, apperr.Validation("Somebody who may approve budgets has to do this")
	}
	return out, nil
}

func (f *purchasingFixture) askForBudget() *askingBudget {
	budget := &askingBudget{}
	f.domain.budgeting = budget
	return budget
}

func (f *purchasingFixture) order(t *testing.T) (row map[string]any, budgetWarnings any) {
	t.Helper()
	row, err := f.repo.Get(context.Background(), "PurchaseOrder", "po-1")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := row["raw_payload"].(map[string]any)
	return row, payload["budget_warnings"]
}

// An order that nobody has to approve waits for the administrators when the
// budget rule wants an approval its submitter may not give.
func TestPurchaseOrderPastItsBudgetWaitsForAnAdministrator(t *testing.T) {
	past := []string{"Budget \"Stock\" is used up"}
	for name, submitted := range map[string]struct {
		status, action string
	}{
		"submitted":              {"draft", "submit"},
		"reworked and submitted": {"rejected", "submit"},
		"approved directly":      {"draft", "approve"},
	} {
		t.Run(name, func(t *testing.T) {
			usePOPolicy(t, map[string]any{"allowed": true, "auto_approve": true})
			f := newPurchasingFixture(t, submitted.status)
			budget := f.askForBudget()
			out, err := f.act(buyerCtx(), submitted.action)
			if err != nil {
				t.Fatal(err)
			}
			order, warned := f.order(t)
			if order["status"] != "submitted" || order["approved_at"] != nil || order["approved_by"] != nil || !reflect.DeepEqual(warned, past) {
				t.Fatalf("the order is stored as %v", order)
			}
			if !reflect.DeepEqual(out["budget_warnings"], past) {
				t.Fatalf("whoever sent it is told %v", out)
			}
			requests := f.requests(t)
			if len(requests) != 1 || requests[0]["status"] != approvalchain.StatusPending || !reflect.DeepEqual(approvalchain.SnapshotOf(requests[0]).RequesterIDs, []string{"buyer"}) {
				t.Fatalf("asked with %v, want one request of the buyer's", requests)
			}
			if chain := approvalchain.SnapshotOf(requests[0]); chain.Name != "Budget rule" || chain.Stages[0].Approver.Role != approvalchain.RoleCompanyAdmin {
				t.Fatalf("%v is asked, want the administrators", chain)
			}

			// Somebody who stands in for an administrator decides it.
			standIn := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "stand-in", Role: "manager"})
			if err := approvalchain.ApplyOutcome(standIn, requests[0], approvalchain.StatusApproved); err != nil {
				t.Fatal(err)
			}
			if order, warned = f.order(t); order["status"] != "approved" || order["approved_by"] != "stand-in" || !reflect.DeepEqual(warned, past) {
				t.Fatalf("the approved order is stored as %v", order)
			}
			if last := budget.reqs[len(budget.reqs)-1]; !last.Approved || last.MayWait {
				t.Fatalf("the budget was asked with %+v once the approval was given", last)
			}
		})
	}
}

// An order that has approvers is held against the budget when they approve it.
func TestPurchaseOrderPastItsBudgetIsNotForEveryApprover(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)
	budget := f.askForBudget()
	if _, err := f.act(buyerCtx(), "submit"); err != nil {
		t.Fatal(err)
	}
	if len(budget.reqs) != 0 {
		t.Fatal("the budget was asked before the order was approved")
	}
	supervisor := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	if err := approvalchain.ApplyOutcome(supervisor, f.requests(t)[0], approvalchain.StatusApproved); err == nil || !strings.Contains(err.Error(), "may approve budgets") {
		t.Fatalf("a supervisor let it past the budget: %v", err)
	}
	if err := approvalchain.ApplyOutcome(adminCtx(), f.requests(t)[0], approvalchain.StatusApproved); err != nil || f.status(t) != "approved" {
		t.Fatalf("an administrator approves it: %v, stored %s", err, f.status(t))
	}
}

// What an earlier check said goes with the next one.
func TestPurchaseOrderKeepsTheLastBudgetWarningsOnly(t *testing.T) {
	usePOPolicy(t, map[string]any{"allowed": true, "auto_approve": true})
	f := newPurchasingFixture(t, "rejected")
	order, _ := f.order(t)
	order["raw_payload"] = map[string]any{"budget_warnings": []any{"Budget \"Stock\" is used up"}, "note": "kept"}
	f.repo.Seed("PurchaseOrder", order)
	f.askForBudget().within = true
	if _, err := f.act(buyerCtx(), "submit"); err != nil {
		t.Fatal(err)
	}
	order, warned := f.order(t)
	if payload, _ := order["raw_payload"].(map[string]any); order["status"] != "approved" || warned != nil || payload["note"] != "kept" {
		t.Fatalf("the order is stored as %v", order)
	}
}

package service

import (
	"context"
	"fmt"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestIssueNewTicketChecksEventMismatchAndPersistsHolderName(t *testing.T) {
	svc, repo, _ := billingFixture(t)
	invoices := &recordingInvoices{svc: svc, repo: repo}
	svc.invoices = invoices

	if _, err := svc.IssueNewTicket(txContext(), map[string]any{
		"ticket_type_id": "tt-free",
		"event_id":       "ev-wrong",
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("mismatched event_id on box office issue: %v", err)
	}

	ticket, err := svc.IssueNewTicket(txContext(), map[string]any{
		"ticket_type_id": "tt-1",
		"event_id":       "ev-1",
		"customer_id":    "cu-1",
		"name":           "Ada Lovelace",
	})
	if err != nil {
		t.Fatalf("IssueNewTicket: %v", err)
	}
	if ticket["name"] != "Ada Lovelace" {
		t.Fatalf("returned ticket name = %v, want Ada Lovelace", ticket["name"])
	}
	stored, err := repo.Get(context.Background(), "IssuedTicket", ticket["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if stored["name"] != "Ada Lovelace" {
		t.Fatalf("stored ticket name = %v, want Ada Lovelace", stored["name"])
	}
}

func TestRedeemTicketRejectsArchivedVoidedAndDraftEvents(t *testing.T) {
	deps, repo := depstest.Stored(t, "IssuedTicket",
		map[string]any{"id": "it-arch", "ticket_type_id": "tt-1", "event_id": "ev-arch", "ticket_code": "A1", "status": "issued"},
		map[string]any{"id": "it-void", "ticket_type_id": "tt-1", "event_id": "ev-void", "ticket_code": "V1", "status": "issued"},
		map[string]any{"id": "it-draft", "ticket_type_id": "tt-1", "event_id": "ev-draft", "ticket_code": "D1", "status": "issued"},
	)
	repo.Seed("Event",
		map[string]any{"id": "ev-arch", "status": "active", "archived": true},
		map[string]any{"id": "ev-void", "status": "voided", "voided": true},
		map[string]any{"id": "ev-draft", "status": "draft"},
	)
	svc := New(deps)
	for _, tc := range []string{"it-arch", "it-void", "it-draft"} {
		ticket, _ := repo.Get(context.Background(), "IssuedTicket", tc)
		if err := svc.RedeemTicket(context.Background(), ticket); err == nil {
			t.Fatalf("%s: expected RedeemTicket to reject inactive event", tc)
		}
	}
}

func TestReversalCandidatesFindsArchivedTicketTypeBeyondPage100(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	for i := 0; i < 105; i++ {
		repo.Seed("TicketType", map[string]any{
			"id": fmt.Sprintf("tt-extra-%03d", i), "event_id": "ev-1",
			"name": fmt.Sprintf("Extra %d", i), "status": "active", "price": 10.0, "quantity_available": 5,
		})
	}
	repo.Seed("TicketType", map[string]any{
		"id": "tt-late-arch", "event_id": "ev-1", "name": "Late Archived",
		"status": "archived", "archived": true, "price": 30.0, "quantity_available": 5, "product_id": "prod-late",
	})
	repo.Seed("IssuedTicket", map[string]any{
		"id": "it-late", "ticket_type_id": "tt-late-arch", "event_id": "ev-1",
		"sale_id": "sale-late", "source_line": 0, "source_unit": 0,
		"status": "issued", "ticket_code": "LATE1", "customer_id": "cu-1",
	})

	if err := inTx(t, deps, func(ctx context.Context) error {
		return svc.ReverseSource(ctx, saleSource("sale-late"), plugincaps.BillingReversal{
			ProductID: "prod-late", Quantity: 1, Ref: "ret-late",
		})
	}); err != nil {
		t.Fatalf("ReverseSource: %v", err)
	}
	stored, err := repo.Get(context.Background(), "IssuedTicket", "it-late")
	if err != nil {
		t.Fatal(err)
	}
	if stored["refund_ref"] != "ret-late" {
		t.Fatalf("expected ticket on archived page-2 TicketType to be refunded, got %+v", stored)
	}
}

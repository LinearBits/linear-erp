package service

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// ownerSays is the company's one rule on a change of a record: it refuses what
// no answers true to.
type ownerSays struct {
	key string
	no  func(facts map[string]any) bool
}

func (r ownerSays) Live(context.Context) (map[string]struct{}, error) {
	return map[string]struct{}{r.key: {}}, nil
}

func (r ownerSays) Describe(context.Context, string) (rulehooks.Rule, error) {
	return rulehooks.Rule{Key: r.key, Title: "The owner's rule", Open: true}, nil
}

func (r ownerSays) Run(_ context.Context, _ string, q rulehooks.Question) (map[string]any, error) {
	return map[string]any{"allowed": !r.no(q.Facts), "message": "The owner says no."}, nil
}

func ownerRule(t *testing.T, key string, no func(map[string]any) bool) {
	t.Helper()
	before, registry, judge := crud.DefaultRegistry(), crud.NewServiceRegistry(), rulehooks.New(rulehooks.Config{})
	judge.Use(ownerSays{key, no})
	registry.SetRules(judge)
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(before) })
}

// A quotation the company's rule does not let out is not mailed first and
// refused afterwards.
func TestEmailSalesDocument_AsksTheRuleBeforeTheMailLeaves(t *testing.T) {
	for limit, wantStatus := range map[float64]string{100: "draft", 200: "sent"} {
		h, mailer := newReceiptHarness(t, permissiveAuthPort{})
		seedEmailDocuments(h)
		ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
		ownerRule(t, "record.quotation.status", func(facts map[string]any) bool {
			return facts["old_status"] == "draft" && facts["new_status"] == "sent" && conv.ToFloat64(facts["total"]) > limit
		})
		_, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"})
		refused := wantStatus == "draft"
		if refused != rulehooks.IsRefusal(err) || (err != nil && !strings.Contains(err.Error(), "The owner says no.")) {
			t.Errorf("a quotation of 102.60 with a limit of %v: %v", limit, err)
		}
		if (len(mailer.sent) == 0) != refused {
			t.Errorf("limit %v: %d mails left", limit, len(mailer.sent))
		}
		if got := listRows(t, h, "Quotation", map[string]any{"id": "q1"})[0]["status"]; got != wantStatus {
			t.Errorf("limit %v: the quotation is %v, want %s", limit, got, wantStatus)
		}
	}
}

// The till hears about a gift card the company does not issue before a card is
// charged for it. A top-up is no new card.
func TestCheckSaleApproval_AsksTheRuleOnNewGiftCards(t *testing.T) {
	ownerRule(t, "record.giftcard.create", func(facts map[string]any) bool {
		return conv.ToFloat64(facts["initial_balance"]) > 500 || facts["currency"] == ""
	})
	for _, tc := range []struct {
		name    string
		line    types.ProcessSaleItem
		total   int64
		blocked bool
	}{
		{"an open value", types.ProcessSaleItem{IsGiftCard: true, ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromInt(800)}, 800, true},
		{"within the limit", types.ProcessSaleItem{IsGiftCard: true, ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromInt(300)}, 300, false},
		{"a top-up", types.ProcessSaleItem{IsGiftCard: true, ProductID: "gift_card", GiftCardNumber: "GC-1", Quantity: 1, UnitPrice: decimal.NewFromInt(800)}, 800, false},
		{"three cards of the catalog", types.ProcessSaleItem{ProductID: "card-300", Quantity: 3, UnitPrice: decimal.NewFromInt(300)}, 900, false},
		{"one dear card of the catalog", types.ProcessSaleItem{ProductID: "card-900", Quantity: 1, UnitPrice: decimal.NewFromInt(900)}, 900, true},
		{"something else", types.ProcessSaleItem{ProductID: "tv", Quantity: 1, UnitPrice: decimal.NewFromInt(900)}, 900, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				for id, product := range map[string]map[string]any{
					"card-300": {"price": 300.0, "product_type": "gift_card"}, "card-900": {"price": 900.0, "product_type": "gift_card"}, "tv": {"price": 900.0},
				} {
					product["id"], product["name"], product["tenant_id"], product["company_id"] = id, id, "tenant-test", "company-test"
					m.Seed("Product", product)
				}
				m.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "tenant-test", "company_id": "company-test", "register_id": "reg-1", "cashier_id": "emp-1", "status": "open"})
			})
			got, err := svc.CheckSaleApproval(ctx, types.ProcessSaleRequest{
				SessionID: "sess-1", WarehouseID: "wh-1", PaymentMethod: "card", Items: []types.ProcessSaleItem{tc.line},
				Subtotal: decimal.NewFromInt(tc.total), Total: decimal.NewFromInt(tc.total),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Blocked != tc.blocked || tc.blocked != (got.Message == "The owner says no.") {
				t.Errorf("the till hears %+v", got)
			}
		})
	}
}

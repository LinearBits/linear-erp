package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type switchedOff map[string]bool

func (s switchedOff) IsEnabled(_ context.Context, flag string) bool {
	if off, ok := s[flag]; ok {
		return !off
	}
	return true
}

// Settings → POS switches hold on the server too: with returns off a return
// is refused before anything is read or written.
func TestProcessReturnRefusedWhenReturnsAreOff(t *testing.T) {
	features.RegisterCompanyFlags(switchedOff{returnsFeatureFlag: true})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	h := newReturnHarness(t, returnCashierAuth{})
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "sale-1", IdempotencyKey: "k1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if !apperr.IsBadRequest(err) || appErrReason(err) != "returns_off" {
		t.Fatalf("err = %v (reason %q), want returns_off", err, appErrReason(err))
	}
}

func TestGiftCardLinesRefusedWhenGiftCardsAreOff(t *testing.T) {
	features.RegisterCompanyFlags(switchedOff{giftCardsFeatureFlag: true})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	svc := &DefaultService{}
	_, err := svc.issueSaleGiftCards(ctx, saleParams{
		TenantID: "t1", CompanyID: "c1", Currency: "USD",
		Items:       []types.ProcessSaleItem{{ProductID: "gc", Quantity: 1, IsGiftCard: true, LineTotal: decimal.NewFromInt(50)}},
		ProductByID: map[string]*types.Product{"gc": {ProductType: "gift_card"}},
	})
	if !apperr.IsBadRequest(err) || appErrReason(err) != "gift_cards_off" {
		t.Fatalf("err = %v (reason %q), want gift_cards_off", err, appErrReason(err))
	}
}

package service

import (
	"context"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type oneCustomerLookup struct {
	plugincaps.CustomerLookupPort
	info *plugincaps.CustomerInfo
}

func (l oneCustomerLookup) GetCustomer(context.Context, string) (*plugincaps.CustomerInfo, error) {
	return l.info, nil
}

// A blocked or archived customer cannot buy at the till; a sale the till
// queued offline before the block still syncs.
func TestInvoiceCustomerID_RefusesABlockedCustomerUnlessQueued(t *testing.T) {
	ctx := context.Background()
	blocked := oneCustomerLookup{info: &plugincaps.CustomerInfo{IsActive: false}}
	if _, err := invoiceCustomerID(ctx, blocked, "cust-1", false); !apperr.IsBadRequest(err) {
		t.Fatalf("blocked customer at the till: err %v, want refused", err)
	}
	if id, err := invoiceCustomerID(ctx, blocked, "cust-1", true); err != nil || id != "cust-1" {
		t.Fatalf("queued sale: %q %v, want it kept", id, err)
	}
	active := oneCustomerLookup{info: &plugincaps.CustomerInfo{IsActive: true}}
	if id, err := invoiceCustomerID(ctx, active, " cust-1 ", false); err != nil || id != "cust-1" {
		t.Fatalf("active customer: %q %v", id, err)
	}
}

// A sale a till queued before two customers were joined belongs to the one that
// is left. At the till the old card is archived and the cashier picks again.
func TestQueuedSaleCustomer_FollowsAMerge(t *testing.T) {
	queued := time.Now()
	s := &DefaultService{customerLookup: oneCustomerLookup{info: &plugincaps.CustomerInfo{MergedInto: "kept"}}}
	for _, tc := range []struct {
		sale saleParams
		want string
	}{
		{saleParams{CustomerID: "old", QueuedAt: &queued}, "kept"},
		{saleParams{CustomerID: "old"}, "old"},
		{saleParams{QueuedAt: &queued}, ""},
	} {
		if got, err := s.queuedSaleCustomer(context.Background(), tc.sale); err != nil || got != tc.want {
			t.Fatalf("customer = %q, %v, want %q", got, err, tc.want)
		}
	}
}

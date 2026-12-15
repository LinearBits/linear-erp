package service

import (
	"context"
	"testing"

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

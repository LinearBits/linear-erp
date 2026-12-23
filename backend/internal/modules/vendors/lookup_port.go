package vendors

import (
	"context"

	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type vendorLookupPort struct {
	svc *vendorsservice.Service
}

// NewVendorLookupPort adapts the vendors service to plugincaps.VendorLookupPort.
func NewVendorLookupPort(svc *vendorsservice.Service) plugincaps.VendorLookupPort {
	return &vendorLookupPort{svc: svc}
}

func (p *vendorLookupPort) GetVendor(ctx context.Context, vendorID string) (*plugincaps.VendorInfo, error) {
	return p.svc.GetVendor(ctx, vendorID)
}

func (p *vendorLookupPort) SupplierPrices(ctx context.Context, queries []plugincaps.SupplierPriceQuery) ([]*plugincaps.SupplierPrice, error) {
	return p.svc.SupplierPrices(ctx, queries)
}

var _ plugincaps.VendorLookupPort = (*vendorLookupPort)(nil)

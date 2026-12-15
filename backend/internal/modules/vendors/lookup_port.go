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

var _ plugincaps.VendorLookupPort = (*vendorLookupPort)(nil)

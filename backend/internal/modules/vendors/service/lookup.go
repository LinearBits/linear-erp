package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// GetVendor returns vendor master data by ID via the CRUD capability.
func (s *Service) GetVendor(ctx context.Context, vendorID string) (*plugincaps.VendorInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.GetVendor")
	defer span.End()
	if strings.TrimSpace(vendorID) == "" {
		return nil, apperr.Validation("vendor_id is required")
	}
	crudPort := s.deps.CRUD
	row, err := crudPort.Get(ctx, "Vendor", vendorID)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound("Vendor", vendorID)
	}
	return vendorInfoFromRow(vendorID, row), nil
}

func vendorInfoFromRow(vendorID string, row map[string]any) *plugincaps.VendorInfo {
	name := strings.TrimSpace(conv.AsString(row["name"]))
	email := strings.TrimSpace(conv.AsString(row["email"]))
	phone := strings.TrimSpace(conv.AsString(row["phone"]))
	status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
	// Archiving sets the archived flag and leaves the status as it was.
	archived := conv.ToBool(row["archived"])
	active := status == "active" && !archived
	return &plugincaps.VendorInfo{
		VendorID: vendorID,
		Name:     name,
		Email:    email,
		Phone:    phone,
		Status:   status,
		Active:   active,
	}
}

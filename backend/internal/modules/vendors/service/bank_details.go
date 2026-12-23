package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var (
	ibanPattern  = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	swiftPattern = regexp.MustCompile(`^[A-Z]{4}[A-Z]{2}[A-Z0-9]{2}([A-Z0-9]{3})?$`)
)

// guardBankWrite refuses setting a supplier's bank details without
// vendorbank:edit: keeping a supplier's record does not extend to deciding
// where its payments go. A blank value on a new supplier sets nothing.
func (s *Service) guardBankWrite(ctx context.Context, data map[string]any, update bool) error {
	for _, field := range entitypolicy.VendorBankFields {
		value, sent := data[field]
		if !sent || (!update && entityplugin.IsBlank(value)) {
			continue
		}
		authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
		if err := authz.CheckPermission(ctx, "vendorbank", plugincaps.ActionEdit); err != nil {
			return apperr.Forbidden("setting a supplier's bank details requires supplier bank rights")
		}
		return nil
	}
	return nil
}

func normalizeBankDetails(data map[string]any) error {
	entityplugin.NormalizeNullableString(data, "bank_name")
	entityplugin.NormalizeNullableString(data, "bank_account_number")
	for _, code := range []struct {
		field, message string
		valid          func(string) bool
	}{
		{"iban", "this IBAN is not valid; check it against the supplier's bank letter", validIBAN},
		{"swift", "a SWIFT code has 8 or 11 letters and digits", swiftPattern.MatchString},
	} {
		raw, sent := data[code.field]
		if !sent {
			continue
		}
		value := strings.ToUpper(strings.Join(strings.Fields(conv.AsString(raw)), ""))
		if value == "" {
			data[code.field] = nil
			continue
		}
		if !code.valid(value) {
			return apperr.Validation(code.message).WithDetails(map[string]any{"field": code.field})
		}
		data[code.field] = value
	}
	return nil
}

// validIBAN checks the shape and the ISO 7064 mod 97 check digits, which
// catch a mistyped or swapped digit.
func validIBAN(iban string) bool {
	if !ibanPattern.MatchString(iban) {
		return false
	}
	remainder := 0
	for _, c := range iban[4:] + iban[:4] {
		if c >= 'A' {
			remainder = (remainder*100 + int(c-'A') + 10) % 97
		} else {
			remainder = (remainder*10 + int(c-'0')) % 97
		}
	}
	return remainder == 1
}

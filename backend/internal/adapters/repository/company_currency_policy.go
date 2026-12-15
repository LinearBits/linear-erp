package repository

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/defaultimage"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

func isCompanyEntity(key string) bool { return key == "company" || key == "companies" }

// normalizeCompanyCurrency enforces the company base currency on generic
// Company writes: required on create, and an update may change it but never
// clear it. The stored value is the uppercased ISO 4217 code.
func normalizeCompanyCurrency(data map[string]any, required bool) error {
	raw, present := data["currency"]
	if !present && !required {
		return nil
	}
	code, err := validation.CompanyCurrency(asString(raw))
	if err != nil {
		return err
	}
	data["currency"] = code
	return nil
}

// applyDefaultCompanyLogo gives a new company without a logo the monogram preset
// picked from its name (default:logo/…); the owner can replace it.
func applyDefaultCompanyLogo(data map[string]any) {
	if strings.TrimSpace(asString(data["logo_url"])) != "" {
		return
	}
	data["logo_url"] = defaultimage.LogoForName(asString(data["name"]))
}

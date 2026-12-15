package tenant

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (s Scope) IsCustomer() bool {
	return strings.EqualFold(strings.TrimSpace(s.Role), "customer") ||
		strings.EqualFold(strings.TrimSpace(s.BaseRoleType), "customer")
}

// CustomerScopeField permits only records that can be bound to the signed-in customer.
func CustomerScopeField(entity string) string {
	switch entitypolicy.NormalizeEntity(entity) {
	case "sale", "salesorder", "invoice", "loyaltyaccount", "loyaltyledger":
		return "customer_id"
	case "customer":
		return "id"
	case "loyaltyprogram":
		return "company_id"
	default:
		return ""
	}
}

func (s Scope) CustomerScopeValue(entity string) string {
	if CustomerScopeField(entity) == "company_id" {
		return strings.TrimSpace(s.CompanyID)
	}
	return strings.TrimSpace(s.CustomerID)
}

func (s Scope) RequireCustomer(customerID string) error {
	if !s.IsCustomer() {
		return nil
	}
	if strings.TrimSpace(s.CustomerID) == "" || strings.TrimSpace(customerID) != strings.TrimSpace(s.CustomerID) {
		return apperr.Forbidden("record outside customer scope")
	}
	return nil
}

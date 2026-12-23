// Package salesperson checks who a sales document names as having sold it. The
// salesperson of a quotation, an order, an invoice or a till sale earns its
// commission, so it has to be an employee of the document's own company.
package salesperson

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Field is the column that names the salesperson on every sales document.
const Field = "sales_rep_id"

// Reader reads one record.
type Reader interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

// Check returns the employee id names, or refuses it when it is not an
// employee of the company. An empty id is nobody, and is allowed.
func Check(ctx context.Context, port Reader, tenantID, companyID, id string) (map[string]any, error) {
	if id = strings.TrimSpace(id); id == "" {
		return nil, nil
	}
	employee, err := port.Get(ctx, "Employee", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if employee == nil || conv.AsString(employee["tenant_id"]) != tenantID || conv.AsString(employee["company_id"]) != companyID {
		return nil, apperr.Validation("the salesperson must be an employee of this company")
	}
	return employee, nil
}

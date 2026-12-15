package credentials

import (
	"context"
	"maps"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// employeeResponse is an employee row as it may be returned to the caller: a
// copy without stored secrets (PIN hash) and without the fields the caller's
// role may not read (compensation, field permissions).
func employeeResponse(ctx context.Context, employee map[string]any) map[string]any {
	if employee == nil {
		return nil
	}
	out := maps.Clone(employee)
	entitypolicy.StripSecretFields(out)
	return platformauth.StripReadRestrictedFields(ctx, "employee", out)
}

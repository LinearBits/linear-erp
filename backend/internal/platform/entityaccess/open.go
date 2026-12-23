package entityaccess

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Open returns the whole stored record, for a caller whose request goes on to
// something made from it: its files, its PDF. It is the caller's company's, they
// may view its kind and it is inside their data scope; a record they may not
// see is not found. The row still holds the fields their role may not read:
// ShowsAll tells whether there are any.
func (s *Service) Open(ctx context.Context, entity, id string) (map[string]any, error) {
	missing := apperr.NotFoundMsg("record not found")
	entity, id = strings.TrimSpace(entity), strings.TrimSpace(id)
	scope := tenant.FromContext(ctx)
	if entity == "" || id == "" || scope.TenantID == "" || scope.CompanyID == "" || scope.IsCustomer() {
		return nil, missing
	}
	if Authorize(plugincaps.WithSilentPermissionCheck(ctx), s.auth, entity, plugincaps.ActionView) != nil {
		return nil, missing
	}
	row, err := s.ServiceFor(entity).Get(ctx, id)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	if company := conv.AsString(row["company_id"]); company != "" && company != scope.CompanyID {
		return nil, missing
	}
	if !s.InScope(ctx, entity, row) {
		return nil, missing
	}
	return row, nil
}

// ShowsAll reports whether the caller may read every field of row that holds
// something. The fields the platform keeps from most roles (credentials, bank
// and pay details) do not count: what is made from a record leaves them out.
func (s *Service) ShowsAll(ctx context.Context, entity string, row map[string]any) bool {
	shown := s.Readable(ctx, entity, row)
	for field, value := range row {
		kept, ok := shown[field]
		if !ok && value != nil && !alwaysRestricted(entity, field) {
			return false
		}
		if field == customfields.Column && ok && holdsMore(value, kept) {
			return false
		}
	}
	return true
}

// ShowsFields is ShowsAll for the named fields of a record: what a document
// prints of the customer or supplier it is for.
func (s *Service) ShowsFields(ctx context.Context, entity string, row map[string]any, fields []string) bool {
	printed := make(map[string]any, len(fields))
	for _, field := range fields {
		value := row[field]
		if text, ok := value.(string); value == nil || ok && strings.TrimSpace(text) == "" {
			continue
		}
		printed[field] = value
	}
	return s.ShowsAll(ctx, entity, printed)
}

// holdsMore reports whether values has a filled field that shown is without.
func holdsMore(values, shown any) bool {
	all, _ := values.(map[string]any)
	kept, _ := shown.(map[string]any)
	for key, value := range all {
		if _, ok := kept[key]; !ok && value != nil {
			return true
		}
	}
	return false
}

// alwaysRestricted are the fields of the entity the platform itself keeps from
// most roles. Another entity's field of the same name is not one: a customer's
// tax number is hidden only where a role says so.
func alwaysRestricted(entity, field string) bool {
	switch entitypolicy.NormalizeEntity(entity) {
	case "vendor":
		if slices.Contains(entitypolicy.VendorBankFields, field) {
			return true
		}
	case "employee":
		if slices.Contains(entitypolicy.EmployeeCompensationFields, field) {
			return true
		}
	}
	return slices.Contains(entitypolicy.CredentialFields, field)
}

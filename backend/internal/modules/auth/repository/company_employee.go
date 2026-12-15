package repository

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EnsureCompanyEmployee gives a staff account that joins companyID (an
// accepted invitation, a role in another company) an employee record there.
// An employee belongs to one company, and the till, cash movements, payroll
// and "own records" all need the person's record in the company they work
// in: without one, a second company's till refuses them.
//
// An existing record of theirs in the company is kept as it is. Otherwise
// HR's unlinked record with their email is linked to them, or a new active
// record is made from the account, with roleType as its till role. A record
// with their email that HR keeps for someone else, or has archived, is left
// alone: the new record then goes without an email.
func EnsureCompanyEmployee(ctx context.Context, crud plugincaps.CRUDPort, users UserRepository, userID, tenantID, companyID, roleType string) error {
	userID, tenantID, companyID = strings.TrimSpace(userID), strings.TrimSpace(tenantID), strings.TrimSpace(companyID)
	roleType = strings.ToLower(strings.TrimSpace(roleType))
	if userID == "" || tenantID == "" || companyID == "" || roleType == "customer" {
		return nil
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, companyID
	ctx = tenant.WithScope(ctx, scope)

	own, _, err := crud.List(ctx, "Employee", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "user_id": userID,
		"include_archived": true, "__full_row": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return apperr.Wrap("look up the member's employee record", err)
	}
	if len(own) > 0 {
		return nil
	}
	user, err := users.FindByID(ctx, userID)
	if err != nil {
		return apperr.Wrap("load the member's account", err)
	}
	email := strings.ToLower(strings.TrimSpace(user.Email))
	if email != "" {
		same, _, err := crud.List(ctx, "Employee", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "email": email,
			"include_archived": true, "__full_row": true, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return apperr.Wrap("look up the employee with the member's email", err)
		}
		if len(same) > 0 {
			emp := same[0]
			if strings.TrimSpace(conv.AsString(emp["user_id"])) == "" && !conv.ToBool(emp["archived"]) {
				if _, err := crud.Update(ctx, "Employee", conv.AsString(emp["id"]), map[string]any{"user_id": userID}); err != nil {
					return apperr.Wrap("link the member's employee record", err)
				}
				return nil
			}
			email = ""
		}
	}
	name := strings.TrimSpace(user.FullName)
	if name == "" {
		local, _, _ := strings.Cut(user.Email, "@")
		name = stringutil.FirstNonEmpty(strings.TrimSpace(local), "Team member")
	}
	firstName, lastName := stringutil.SplitName(name)
	payload := map[string]any{
		"tenant_id":         tenantID,
		"company_id":        companyID,
		"user_id":           userID,
		"employment_status": "active",
		"first_name":        firstName,
		"last_name":         lastName,
		"full_name":         name,
		"pos_role":          roleType,
	}
	if email != "" {
		payload["email"] = email
	}
	if mobile := strings.TrimSpace(user.Mobile); mobile != "" {
		payload["mobile"] = mobile
		payload["phone"] = mobile
	}
	if position := strings.TrimSpace(user.Position); position != "" {
		payload["job_title"] = position
	}
	if _, err := crud.Create(ctx, "Employee", payload); err != nil {
		return apperr.Wrap("create the member's employee record", err)
	}
	return nil
}

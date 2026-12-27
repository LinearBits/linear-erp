package repository

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CreateEmployee records the person behind a sign-in the way HR records
// somebody: hired today unless the payload says otherwise, and numbered when
// the company numbers its employees. The caller announces the record, once it
// is complete (AnnounceHire).
func CreateEmployee(ctx context.Context, port plugincaps.CRUDPort, payload map[string]any) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	tenantID := stringutil.FirstNonEmpty(strings.TrimSpace(conv.AsString(payload["tenant_id"])), scope.TenantID)
	companyID := stringutil.FirstNonEmpty(strings.TrimSpace(conv.AsString(payload["company_id"])), scope.CompanyID)
	if strings.TrimSpace(conv.AsString(payload["hire_date"])) == "" {
		payload["hire_date"] = companyday.TodayString(ctx, port, companyID, time.Now())
	}
	if strings.TrimSpace(conv.AsString(payload["employee_number"])) == "" && tenantID != "" && companyID != "" {
		number, err := nextEmployeeNumber(ctx, port, tenantID, companyID)
		if err != nil {
			return nil, err
		}
		if number != "" {
			payload["employee_number"] = number
		}
	}
	return port.Create(ctx, "Employee", payload)
}

// nextEmployeeNumber is the company's next free employee number, "" when it
// does not number its employees.
func nextEmployeeNumber(ctx context.Context, port plugincaps.CRUDPort, tenantID, companyID string) (string, error) {
	settings, err := hrsettings.Load(ctx, port, companyID)
	if err != nil {
		return "", apperr.Wrap("read the company's employee numbering", err)
	}
	if !settings.EmployeeNumberAuto {
		return "", nil
	}
	for attempt := 0; attempt < 100; attempt++ {
		n, err := docnumber.Next(ctx, nil, tenantID, companyID, "employee")
		if err != nil {
			return "", err
		}
		number := settings.EmployeeNumber(n)
		taken, _, err := port.List(ctx, "Employee", map[string]any{
			"company_id": companyID, "employee_number": number, "include_archived": true, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return "", apperr.Wrap("look up the employee number", err)
		}
		if len(taken) == 0 {
			return number, nil
		}
	}
	return "", apperr.Conflict("could not find a free employee number; type one in")
}

// AnnounceHire tells workflows and the company's own rules about an employee
// record made with CreateEmployee.
func AnnounceHire(ctx context.Context, employee map[string]any) error {
	return crud.PublishCreated(tenant.WithRowScope(ctx, employee), "Employee", conv.AsString(employee["id"]), entitypolicy.WithoutSecretFields(employee))
}

// AnnounceEmployeeChange tells them about a change this module made to one.
func AnnounceEmployeeChange(ctx context.Context, employee map[string]any) error {
	return crud.PublishUpdated(tenant.WithRowScope(ctx, employee), "Employee", conv.AsString(employee["id"]), nil, entitypolicy.WithoutSecretFields(employee))
}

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
func EnsureCompanyEmployee(ctx context.Context, port plugincaps.CRUDPort, users UserRepository, userID, tenantID, companyID, roleType string) error {
	userID, tenantID, companyID = strings.TrimSpace(userID), strings.TrimSpace(tenantID), strings.TrimSpace(companyID)
	roleType = strings.ToLower(strings.TrimSpace(roleType))
	if userID == "" || tenantID == "" || companyID == "" || roleType == "customer" {
		return nil
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, companyID
	ctx = tenant.WithScope(ctx, scope)

	own, _, err := port.List(ctx, "Employee", map[string]any{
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
		same, _, err := port.List(ctx, "Employee", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "email": email,
			"include_archived": true, "__full_row": true, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return apperr.Wrap("look up the employee with the member's email", err)
		}
		if len(same) > 0 {
			emp := same[0]
			if strings.TrimSpace(conv.AsString(emp["user_id"])) == "" && !conv.ToBool(emp["archived"]) {
				linked, err := port.Update(ctx, "Employee", conv.AsString(emp["id"]), map[string]any{"user_id": userID})
				if err != nil {
					return apperr.Wrap("link the member's employee record", err)
				}
				return AnnounceEmployeeChange(ctx, linked)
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
	created, err := CreateEmployee(ctx, port, payload)
	if err != nil {
		return apperr.Wrap("create the member's employee record", err)
	}
	return AnnounceHire(ctx, created)
}

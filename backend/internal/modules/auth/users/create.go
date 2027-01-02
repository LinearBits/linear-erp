package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// normalizeEmail returns the form a login email is stored and looked up in.
// strongestRoleType picks the highest-privilege non-empty role type from roles
// (falling back to the first non-empty one when ranks tie).
func strongestRoleType(roles []plugincaps.CompanyRole) string {
	best := ""
	bestLevel := int(^uint(0) >> 1)
	for _, r := range roles {
		rt := strings.TrimSpace(r.RoleType)
		if rt == "" {
			continue
		}
		lvl := rolelevel.AssignmentLevel(rt)
		if best == "" || lvl < bestLevel {
			best = rt
			bestLevel = lvl
		}
	}
	return best
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateCreateUserInput(input types.CreateUserInput) error {
	var ve validation.Errors
	ve.Add(validation.Required("email", input.Email))
	if !input.LinearBitsMember {
		ve.Add(validation.Required("password", input.Password))
	}
	if input.Email != "" {
		ve.Add(validation.Email("email", input.Email))
	}
	if input.Password != "" {
		ve.Add(validation.PasswordStrength(input.Password))
	}
	return ve.ToError()
}

func (s *Service) CreateUser(ctx context.Context, input types.CreateUserInput) (*types.User, error) {
	// Sign-in, password reset and SSO look accounts up by the lower-cased
	// address, so one stored with capitals could never be signed in to.
	input.Email = normalizeEmail(input.Email)
	if err := validateCreateUserInput(input); err != nil {
		return nil, err
	}

	resolved, err := tenant.ResolveScope(ctx, input.TenantID, input.CompanyID)
	if err != nil {
		return nil, err
	}
	tenantID := strings.TrimSpace(resolved.TenantID)
	companyID := strings.TrimSpace(resolved.CompanyID)
	if err := s.validateNewUserCompany(ctx, tenantID, companyID); err != nil {
		return nil, err
	}

	_, err = s.userRepo.FindByEmail(ctx, input.Email)
	if err == nil {
		return nil, types.ErrEmailTaken
	}
	if !errors.Is(err, types.ErrUserNotFound) {
		return nil, apperr.Internal("failed to check existing user", err)
	}

	password := input.Password
	var passwordHash string
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), credentials.HashCost)
		if err != nil {
			return nil, apperr.Internal("hash password", err)
		}
		passwordHash = string(hash)
	} else if !input.LinearBitsMember {
		return nil, apperr.Validation("password is required")
	}

	resolvedRole := stringutil.FirstNonEmpty(input.Role, input.RoleType, strongestRoleType(input.Roles))
	userID := uuid.New().String()
	user := &types.User{
		ID:               userID,
		TenantID:         tenantID,
		DefaultTenantID:  tenantID,
		DefaultCompanyID: companyID,
		Email:            input.Email,
		PasswordHash:     passwordHash,
		LinearBitsMember: input.LinearBitsMember,
		FullName:         input.FullName,
		EmployeeID:       strings.TrimSpace(input.EmployeeID),
		CustomerID:       strings.TrimSpace(input.CustomerID),
		Mobile:           input.Mobile,
		Position:         input.Position,
		DepartmentName:   input.Department,
		AvatarURL:        input.AvatarURL,
		BadgeID:          input.BadgeID,
		Barcode:          input.Barcode,
		EmployeeNumber:   input.EmployeeNum,
		RoleType:         resolvedRole,
		Status:           "active",
		IsVerified:       input.EmailVerified,
	}
	if strings.TrimSpace(input.HireDate) != "" {
		parsedHireDate, err := conv.ParseDate(input.HireDate)
		if err != nil {
			return nil, apperr.Validation("the hire date must be a date like 2026-03-31").WithDetails(map[string]any{"field": "hire_date"})
		}
		user.HireDate = &parsedHireDate
	}

	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, tx db.Tx) error {
		announceEmployee := authrepo.AnnounceEmployeeChange
		user.EmployeeID = strings.TrimSpace(input.EmployeeID)
		// Staff logins get an employee record; customer logins do not. An
		// employee of the company HR already recorded with this work email is
		// the same person: the account links to that record.
		if user.EmployeeID == "" && tenantID != "" && user.CustomerID == "" {
			existing, err := s.employeeForNewUser(txCtx, tenantID, companyID, input.Email)
			if err != nil {
				return err
			}
			if existing != "" {
				user.EmployeeID = existing
			}
		}
		if user.EmployeeID == "" && tenantID != "" && user.CustomerID == "" {
			user.EmployeeID = uuid.New().String()
			if err := s.createDefaultEmployeeForUser(txCtx, user.EmployeeID, input, tenantID, companyID); err != nil {
				logging.InfraEvent(
					txCtx, slog.LevelError, "auth.user.default_employee_create_failed",
					slog.String("user_id", userID),
					slog.String("employee_id", user.EmployeeID),
				)
				return apperr.Wrap("create default employee for user", err)
			}
			announceEmployee = authrepo.AnnounceHire
		}

		if user.EmployeeID != "" {
			if err := s.employeeLinkAvailable(txCtx, user.EmployeeID, userID); err != nil {
				return err
			}
		}

		if err := s.userRepo.Create(txCtx, user); err != nil {
			if pgerr.IsUniqueViolationOf(err, "users_email") || pgerr.IsUniqueViolationOf(err, "users_email_key") {
				return types.ErrEmailTaken
			}
			return apperr.Internal("create user", err)
		}

		if user.EmployeeID != "" {
			if err := s.syncEmployeeUserLink(txCtx, user.EmployeeID, user.ID, "", announceEmployee); err != nil {
				return err
			}
		}

		if input.Role != "" {
			if err := s.roles.EnsureUserRole(txCtx, user.ID, input.Role, user.TenantID, user.DefaultCompanyID); err != nil {
				return apperr.Wrap("assign role to user", err)
			}
		}
		if len(input.Roles) > 0 {
			if err := entitlements.AdmitPeople(txCtx, tenantID, func() error {
				for _, role := range input.Roles {
					if err := s.userRepo.AddCompanyAccess(txCtx, &types.UserCompanyAccess{
						ID: uuid.NewString(), UserID: user.ID, CompanyID: companyID,
						RoleType: role.RoleType, RoleID: role.RoleID, WarehouseIDs: role.WarehouseIDs,
					}); err != nil {
						return apperr.Wrap("give roles to user", err)
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}

		return s.publishUserCreated(txCtx, user, resolvedRole)
	})

	if err != nil {
		return nil, err
	}

	return user, nil
}

// employeeForNewUser is the id of the company's unlinked employee with the
// new account's email, "" when there is none. One already linked to another
// account, or archived (a former employee), is refused: the email cannot
// name a second person, and a former employee is restored first.
func (s *Service) employeeForNewUser(ctx context.Context, tenantID, companyID, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || companyID == "" {
		return "", nil
	}
	rows, _, err := s.crud.List(ctx, "Employee", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "email": email,
		"include_archived": true, "__full_row": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return "", apperr.Wrap("look up the employee with this email", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	emp := rows[0]
	name := strings.TrimSpace(conv.AsString(emp["full_name"]))
	switch {
	case strings.TrimSpace(conv.AsString(emp["user_id"])) != "":
		return "", apperr.Conflict("employee " + name + " already has this email and is linked to another user account")
	case conv.ToBool(emp["archived"]):
		return "", apperr.Conflict("employee " + name + " has this email but is archived; restore them before creating their account")
	}
	return strings.TrimSpace(conv.AsString(emp["id"])), nil
}

func (s *Service) createDefaultEmployeeForUser(
	ctx context.Context,
	employeeID string,
	input types.CreateUserInput,
	tenantID, companyID string,
) error {
	firstName, lastName := stringutil.SplitName(input.FullName)
	payload := map[string]any{
		"id":                employeeID,
		"tenant_id":         strings.TrimSpace(tenantID),
		"company_id":        companyID,
		"email":             strings.TrimSpace(input.Email),
		"employment_status": "active",
		"first_name":        firstName,
		"last_name":         lastName,
		"full_name":         strings.TrimSpace(input.FullName),
		"phone":             strings.TrimSpace(input.Mobile),
		"mobile":            strings.TrimSpace(input.Mobile),
		"job_title":         strings.TrimSpace(input.Position),
	}
	if employeeNumber := strings.TrimSpace(input.EmployeeNum); employeeNumber != "" {
		payload["employee_number"] = employeeNumber
	}
	if badgeID := strings.TrimSpace(input.BadgeID); badgeID != "" {
		payload["badge_id"] = badgeID
	}
	if barcode := strings.TrimSpace(input.Barcode); barcode != "" {
		payload["barcode"] = barcode
	}
	// pos_role: the explicit PosRole when one was sent (empty is "No POS
	// Access": the employee gets none), otherwise the system role. This allows
	// employees to have a different POS terminal role vs system role.
	if input.PosRole != nil {
		if posRole := strings.TrimSpace(*input.PosRole); posRole != "" {
			payload["pos_role"] = posRole
		}
	} else if roleType := strings.TrimSpace(stringutil.FirstNonEmpty(input.RoleType, input.Role)); roleType != "" {
		payload["pos_role"] = roleType
	}
	if strings.TrimSpace(input.HireDate) != "" {
		payload["hire_date"] = strings.TrimSpace(input.HireDate)
	}
	_, err := authrepo.CreateEmployee(ctx, s.crud, payload)
	return err
}

type createUserRequestData struct {
	TenantID  string
	CompanyID string
	Email     string
	Password  string
	FullName  string
	Role      string
	RoleType  string
	Roles     []plugincaps.CompanyRole
	// PosRole is the dedicated POS terminal role for the linked employee.
	PosRole     *string
	EmployeeID  string
	EmployeeNum string
	Mobile      string
	Position    string
	Department  string
	AvatarURL   string
	BadgeID     string
	Barcode     string
	HireDate    string
}

func (s *Service) validateNewUserCompany(ctx context.Context, tenantID, companyID string) error {
	companyID = strings.TrimSpace(companyID)
	if companyID == "" {
		return nil
	}
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return apperr.Validation("tenant_id is required when company_id is set")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	owner, err := s.userRepo.GetCompanyTenantID(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID}), companyID)
	if err != nil {
		return apperr.Internal("failed to verify company existence", err)
	}
	if owner != tenantID {
		return apperr.Validation("company_id is not valid for this tenant")
	}
	if resolved.Scope.Role == "platform_admin" {
		return nil
	}
	// Allow anonymous callers (public registration) or newly registered users without roles (onboarding)
	// to proceed without existing company access check.
	// The caller identity is verified at the route/middleware level.
	if resolved.UserID == "" || resolved.Role == "" {
		return nil
	}
	allowed, err := s.companyAccess.CheckUserCompanyAccess(ctx, resolved.UserID, companyID, tenantID)
	if err != nil {
		return apperr.Internal("failed to verify company access", err)
	}
	if !allowed {
		return apperr.Forbidden("cannot assign users to this company")
	}
	return nil
}

func resolveCreateUserTenant(ctx context.Context, requestedTenantID, role string) (string, error) {
	resolved, err := tenant.ResolveScope(ctx, requestedTenantID, "")
	if err != nil {
		return "", err
	}
	tenantID := resolved.TenantID
	if tenantID == "" && role != "platform_admin" {
		return "", apperr.Validation("tenant_id is required to create a user")
	}
	return tenantID, nil
}

func (s *Service) validateCreateUserRole(ctx context.Context, role string) error {
	if role == "" {
		return nil
	}
	if !rolelevel.CanAssign(access.GrantingRole(ctx), role) {
		return types.ErrCannotAssignRole
	}
	return nil
}

func toCreateUserInput(data createUserRequestData) types.CreateUserInput {
	role := stringutil.FirstNonEmpty(data.Role, data.RoleType)
	if len(data.Roles) > 0 {
		role = ""
	}
	return types.CreateUserInput{
		Role:        role,
		TenantID:    data.TenantID,
		CompanyID:   data.CompanyID,
		Email:       data.Email,
		Password:    data.Password,
		FullName:    data.FullName,
		Roles:       data.Roles,
		EmployeeID:  data.EmployeeID,
		Mobile:      data.Mobile,
		Position:    data.Position,
		AvatarURL:   data.AvatarURL,
		Department:  data.Department,
		EmployeeNum: data.EmployeeNum,
		BadgeID:     data.BadgeID,
		Barcode:     data.Barcode,
		RoleType:    data.RoleType,
		PosRole:     data.PosRole,
		HireDate:    data.HireDate,
	}
}

func (s *Service) CreateUserWithDetails(
	ctx context.Context,
	req types.CreateUserWithDetailsRequest,
) (*types.User, error) {
	if _, err := tenant.ResolveScope(ctx, "", ""); err != nil {
		return nil, err
	}
	if err := s.validateCreateUserRole(ctx, req.Role); err != nil {
		return nil, err
	}
	// The till role is a role grant too: as on update, never above the caller's own.
	if req.PosRole != nil {
		if posRole := strings.TrimSpace(*req.PosRole); posRole != "" && !rolelevel.CanAssign(access.GrantingRole(ctx), posRole) {
			return nil, types.ErrCannotAssignRole
		}
	} else if roleType := strings.TrimSpace(req.RoleType); roleType != "" && !strings.EqualFold(roleType, strings.TrimSpace(req.Role)) {
		// With no till role sent, the new employee's is the role_type: a
		// role_type that differs from the (checked) role is checked as well.
		if !rolelevel.CanAssign(access.GrantingRole(ctx), roleType) {
			return nil, types.ErrCannotAssignRole
		}
	}
	tenantID, err := resolveCreateUserTenant(ctx, req.TenantID, req.Role)
	if err != nil {
		return nil, err
	}
	var roles []plugincaps.CompanyRole
	if len(req.Roles) > 0 {
		company, err := tenant.ResolveScope(ctx, tenantID, req.CompanyID)
		if err != nil {
			return nil, err
		}
		if company.CompanyID == "" {
			return nil, apperr.Validation("choose the company these roles are for").WithDetails(map[string]any{"field": "company_id"})
		}
		if roles, err = s.roles.CheckRolesToGive(ctx, company.CompanyID, req.Roles); err != nil {
			return nil, err
		}
		// The employee record takes the strongest as its till role, as with one.
		req.Role, req.RoleType = "", roles[0].RoleType
	}
	password := req.Password
	if password == "" {
		password = uuid.New().String() + "A1!"
	}
	return s.CreateUser(ctx, toCreateUserInput(createUserRequestData{
		TenantID:    tenantID,
		CompanyID:   req.CompanyID,
		Email:       req.Email,
		Password:    password,
		FullName:    req.FullName,
		Role:        req.Role,
		RoleType:    req.RoleType,
		Roles:       roles,
		PosRole:     req.PosRole,
		EmployeeID:  req.EmployeeID,
		EmployeeNum: req.EmployeeNum,
		Mobile:      req.Mobile,
		Position:    req.Position,
		Department:  req.Department,
		AvatarURL:   req.AvatarURL,
		BadgeID:     req.BadgeID,
		Barcode:     req.Barcode,
		HireDate:    req.HireDate,
	}))
}

func (s *Service) publishUserCreated(ctx context.Context, user *types.User, role string) error {
	// A self-signup owner has no workspace yet: there is no tenant to deliver
	// the event to (its workflows and subscribers live in one), and the
	// outbox refuses a tenant-less event. The workspace is created at
	// onboarding, with the owner already in it.
	if strings.TrimSpace(user.TenantID) == "" {
		return nil
	}
	record := accountRecord(user)
	record["role"] = role
	if err := s.outbox.PublishEventTx(ctx, events.UserCreated, user.TenantID, user.DefaultCompanyID, user.ID,
		events.MarkRecordChange(record, events.RecordCreated, "", user.Status)); err != nil {
		return err
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "User", user.ID, "user_created", map[string]any{
		"email": user.Email, "role": role, "company_id": user.DefaultCompanyID,
	})
	return nil
}

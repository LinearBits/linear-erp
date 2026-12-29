package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (r *postgresUserRepository) Create(ctx context.Context, u *types.User) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" {
		if scope.SignupMode == tenant.SignupModeTenantBootstrap {
			if strings.TrimSpace(u.TenantID) != "" {
				return fmt.Errorf("create user: tenant_id not allowed during tenant bootstrap")
			}
		} else if !scope.IsSuperAdmin() {
			// A tenant-less setup_admin is a self-signup account, not an
			// operator: it may not create users in arbitrary tenants.
			return fmt.Errorf("create user: tenant scope required")
		}
	} else {
		if strings.TrimSpace(u.TenantID) == "" {
			u.TenantID = scope.TenantID
		} else if strings.TrimSpace(u.TenantID) != scope.TenantID && !scope.IsSuperAdmin() {
			return fmt.Errorf("create user: tenant_id does not match request scope")
		}
	}

	const q = `INSERT INTO workspace_members (
		id, tenant_id, email, password_hash, full_name, status,
		employee_id, mobile, position, department_name,
		hire_date, avatar_url, badge_id, barcode, employee_number,
		address, city, state, zip_code, country,
		emergency_contact_name, emergency_contact_phone, emergency_contact_relation,
		bio, social_links, skills, manager_id, default_tenant_id, default_company_id,
		invitation_token, invitation_expires, current_session, theme_preferences, layout_settings,
		onboarding_completed, onboarding_goal, onboarding_completed_at, onboarding_skipped, onboarding_checklist_dismissed, first_time_experience_dismissed,
		page_visits, table_columns, pos_config, app_id, is_verified, is_service, collaborator_role,
		password_reset_token, password_reset_expires, password_last_changed, must_change_password,
		view_preferences, app_settings, email_preferences,
		customer_id, created_at, updated_at, linearbits_member, pos_only
	) VALUES (
		$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,
		$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,
		$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,
		$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,
		$41,$42,$43,$44,$45,$46,$47,$48,$49,$50,
		$51,$52,$53,$54,$55,$56,$57,$58,$59
	)`

	now := time.Now()
	u.CreatedAt = now
	u.UpdatedAt = now
	if u.Status == "" {
		u.Status = "active"
	}

	_, err := r.querier(ctx).Exec(
		ctx, q,
		u.ID, nullString(u.TenantID), u.Email, nullString(u.PasswordHash), u.FullName, u.Status,
		nullString(u.EmployeeID), u.Mobile, u.Position, u.DepartmentName,
		u.HireDate, u.AvatarURL, u.BadgeID, u.Barcode, u.EmployeeNumber,
		u.Address, u.City, u.State, u.ZipCode, u.Country,
		u.EmergencyContactName, u.EmergencyContactPhone, u.EmergencyContactRelation,
		u.Bio, u.SocialLinks, u.Skills, nullString(u.ManagerID), nullString(u.DefaultTenantID), nullString(u.DefaultCompanyID),
		u.InvitationToken, u.InvitationExpires, u.CurrentSession, u.ThemePreferences, u.LayoutSettings,
		u.OnboardingCompleted, u.OnboardingGoal, u.OnboardingCompletedAt, u.OnboardingSkipped, u.OnboardingChecklistDismissed, u.FirstTimeExperienceDismissed,
		nullJSONB(
			u.PageVisits,
		), nullJSONB(u.TableColumns), nullJSONB(u.PosConfig), nullString(u.AppID), u.IsVerified, u.IsService, u.CollaboratorRole,
		u.PasswordResetToken, u.PasswordResetExpires, u.PasswordLastChanged, u.MustChangePassword,
		nullJSONB(u.ViewPreferences), nullJSONB(u.AppSettings), nullJSONB(u.NotificationPreferences),
		nullString(u.CustomerID), u.CreatedAt, u.UpdatedAt, u.LinearBitsMember, u.PosOnly,
	)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// Update writes the account's profile and settings columns. The password
// hash is not among them (UpdatePassword): a profile save from a stale
// in-memory user must never put an old password back. Neither is the status
// (UpdateStatus): it would reopen an account suspended since the user was read.
//
// An account an administrator made is linked to a LinearBits profile by its
// email, so moving it to another email drops that link: the next person to
// sign in with the new address takes it over. A member who joined by
// invitation keeps their account whatever its email.
func (r *postgresUserRepository) Update(ctx context.Context, u *types.User) error {
	args := []any{
		u.ID, nullString(u.TenantID), u.Email, u.FullName,
		nullString(u.EmployeeID), u.Mobile, u.Position, u.DepartmentName,
		u.HireDate, u.AvatarURL, u.BadgeID, u.Barcode, u.EmployeeNumber,
		u.Address, u.City, u.State, u.ZipCode, u.Country,
		u.EmergencyContactName, u.EmergencyContactPhone, u.EmergencyContactRelation,
		u.Bio, u.SocialLinks, u.Skills, nullString(u.ManagerID), nullString(u.DefaultTenantID), nullString(u.DefaultCompanyID),
		u.InvitationToken, u.InvitationExpires, u.CurrentSession, u.ThemePreferences, u.LayoutSettings,
		u.OnboardingCompleted, u.OnboardingGoal, u.OnboardingCompletedAt, u.OnboardingSkipped, u.OnboardingChecklistDismissed, u.FirstTimeExperienceDismissed,
		nullJSONB(
			u.PageVisits,
		), nullJSONB(u.TableColumns), nullJSONB(u.PosConfig), nullString(u.AppID), u.IsVerified, u.IsService, u.CollaboratorRole,
		u.PasswordResetToken, u.PasswordResetExpires, u.PasswordLastChanged, u.MustChangePassword,
		nullJSONB(u.ViewPreferences), nullJSONB(u.AppSettings), nullJSONB(u.NotificationPreferences),
	}
	u.UpdatedAt = time.Now()
	args = append(args, u.UpdatedAt)
	args, where := userUpdateScope(ctx, u, args)
	q := pgkit.FormatSQL(`UPDATE workspace_members SET
		tenant_id=$2, email=$3, full_name=$4,
		employee_id=$5, mobile=$6, position=$7, department_name=$8,
		hire_date=$9, avatar_url=$10, badge_id=$11, barcode=$12, employee_number=$13,
		address=$14, city=$15, state=$16, zip_code=$17, country=$18,
		emergency_contact_name=$19, emergency_contact_phone=$20, emergency_contact_relation=$21,
		bio=$22, social_links=$23, skills=$24, manager_id=$25, default_tenant_id=$26, default_company_id=$27,
		invitation_token=$28, invitation_expires=$29, current_session=$30, theme_preferences=$31, layout_settings=$32,
		onboarding_completed=$33, onboarding_goal=$34, onboarding_completed_at=$35, onboarding_skipped=$36, onboarding_checklist_dismissed=$37, first_time_experience_dismissed=$38,
		page_visits=$39, table_columns=$40, pos_config=$41, app_id=$42, is_verified=$43, is_service=$44, collaborator_role=$45,
		password_reset_token=$46, password_reset_expires=$47, password_last_changed=$48, must_change_password=$49,
		view_preferences=$50, app_settings=$51, email_preferences=$52,
		user_id=CASE WHEN linearbits_member OR lower(email)=lower($3) THEN user_id END,
		updated_at=$53
	WHERE %s`, pgkit.LiteralSQL(where)).SQL()
	_, err := r.querier(ctx).Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	return nil
}

// UpdateStatus stores whether the account may sign in and nothing else.
func (r *postgresUserRepository) UpdateStatus(ctx context.Context, u *types.User) error {
	u.UpdatedAt = time.Now()
	args, where := userUpdateScope(ctx, u, []any{u.ID, u.Status, u.UpdatedAt})
	if _, err := r.querier(ctx).Exec(ctx, `UPDATE workspace_members
		SET status=$2, updated_at=$3,
		    host_sign_in_after=CASE WHEN status IS DISTINCT FROM $2 AND $2 = 'active'
		        THEN clock_timestamp() ELSE host_sign_in_after END
		WHERE `+where, args...); err != nil {
		return fmt.Errorf("update user status: %w", err)
	}
	return nil
}

// UpdatePassword stores the user's password hash and nothing else but the
// must-change flag: the user has just chosen this password, so a change asked
// for by an administrator (must_change_password) is now done. Hashing takes
// long enough that a whole-row write would put back a status an administrator
// changed since the user was read.
func (r *postgresUserRepository) UpdatePassword(ctx context.Context, u *types.User) error {
	u.UpdatedAt = time.Now()
	done := false
	u.MustChangePassword = &done
	args, where := userUpdateScope(ctx, u, []any{u.ID, u.PasswordHash, u.UpdatedAt})
	if _, err := r.querier(ctx).Exec(ctx, `UPDATE workspace_members SET password_hash=$2, must_change_password=false, updated_at=$3 WHERE `+where, args...); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	return nil
}

// userUpdateScope is the WHERE clause of a user update: the row with id $1,
// within the caller's tenant (or the user's own in token-verified flows) so
// no update crosses tenants. It appends the tenant argument to args.
func userUpdateScope(ctx context.Context, u *types.User, args []any) ([]any, string) {
	scope := tenant.FromContext(ctx)
	switch {
	case strings.TrimSpace(scope.TenantID) != "":
		args = append(args, scope.TenantID)
	case strings.TrimSpace(u.TenantID) == "":
		return args, "id=$1 AND tenant_id IS NULL"
	default:
		// Platform operators, and unauthenticated token-verified flows (email
		// verification, password reset): the user's existing tenant.
		args = append(args, u.TenantID)
	}
	return args, fmt.Sprintf("id=$1 AND tenant_id=$%d", len(args))
}

// Upsert inserts or updates a user by id (for seed: ON CONFLICT (id) DO UPDATE).
// Tenant scope is enforced on the update path via a WHERE guard.
func (r *postgresUserRepository) Upsert(ctx context.Context, u *types.User) error {
	scope := tenant.FromContext(ctx)

	if u.Status == "" {
		u.Status = "active"
	}

	// Build tenant WHERE guard for the update path (required).
	var updateWhere string
	if strings.TrimSpace(scope.TenantID) != "" {
		updateWhere = " WHERE workspace_members.tenant_id = $2"
	} else if strings.TrimSpace(u.TenantID) == "" {
		updateWhere = " WHERE workspace_members.tenant_id IS NULL"
	} else if scope.IsSuperAdmin() || scope.IsSetupAdmin() {
		updateWhere = " WHERE workspace_members.tenant_id = $2"
	} else {
		return fmt.Errorf("upsert user: tenant scope required for update path")
	}

	q := pgkit.FormatSQL(`INSERT INTO workspace_members (
		id, tenant_id, email, password_hash, full_name, status,
		employee_id, mobile, position, department_name,
		hire_date, avatar_url, badge_id, barcode, employee_number,
		address, city, state, zip_code, country,
		emergency_contact_name, emergency_contact_phone, emergency_contact_relation,
		bio, social_links, skills, manager_id, default_tenant_id, default_company_id,
		invitation_token, invitation_expires, current_session, theme_preferences, layout_settings,
		onboarding_completed, onboarding_goal, onboarding_completed_at, onboarding_skipped, onboarding_checklist_dismissed, first_time_experience_dismissed,
		page_visits, table_columns, pos_config, app_id, is_verified, is_service, collaborator_role,
		password_reset_token, password_reset_expires, password_last_changed, must_change_password,
		view_preferences, app_settings, email_preferences,
		created_at, updated_at
	) VALUES (
		$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,
		$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,
		$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,
		$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,
		$41,$42,$43,$44,$45,$46,$47,$48,$49,$50,
		$51,$52,$53,$54,$55,$56
	)
	ON CONFLICT (id) DO UPDATE SET
		tenant_id=EXCLUDED.tenant_id, email=EXCLUDED.email, password_hash=EXCLUDED.password_hash, full_name=EXCLUDED.full_name, status=EXCLUDED.status,
		employee_id=EXCLUDED.employee_id, mobile=EXCLUDED.mobile, position=EXCLUDED.position, department_name=EXCLUDED.department_name,
		hire_date=EXCLUDED.hire_date, avatar_url=EXCLUDED.avatar_url, badge_id=EXCLUDED.badge_id, barcode=EXCLUDED.barcode, employee_number=EXCLUDED.employee_number,
		address=EXCLUDED.address, city=EXCLUDED.city, state=EXCLUDED.state, zip_code=EXCLUDED.zip_code, country=EXCLUDED.country,
		emergency_contact_name=EXCLUDED.emergency_contact_name, emergency_contact_phone=EXCLUDED.emergency_contact_phone, emergency_contact_relation=EXCLUDED.emergency_contact_relation,
		bio=EXCLUDED.bio, social_links=EXCLUDED.social_links, skills=EXCLUDED.skills, manager_id=EXCLUDED.manager_id, default_tenant_id=EXCLUDED.default_tenant_id, default_company_id=EXCLUDED.default_company_id,
		invitation_token=EXCLUDED.invitation_token, invitation_expires=EXCLUDED.invitation_expires, current_session=EXCLUDED.current_session, theme_preferences=EXCLUDED.theme_preferences, layout_settings=EXCLUDED.layout_settings,
		onboarding_completed=EXCLUDED.onboarding_completed, onboarding_goal=EXCLUDED.onboarding_goal, onboarding_completed_at=EXCLUDED.onboarding_completed_at, onboarding_skipped=EXCLUDED.onboarding_skipped, onboarding_checklist_dismissed=EXCLUDED.onboarding_checklist_dismissed, first_time_experience_dismissed=EXCLUDED.first_time_experience_dismissed,
		page_visits=EXCLUDED.page_visits, table_columns=EXCLUDED.table_columns, pos_config=EXCLUDED.pos_config, app_id=EXCLUDED.app_id, is_verified=EXCLUDED.is_verified, is_service=EXCLUDED.is_service, collaborator_role=EXCLUDED.collaborator_role,
		password_reset_token=EXCLUDED.password_reset_token, password_reset_expires=EXCLUDED.password_reset_expires, password_last_changed=EXCLUDED.password_last_changed, must_change_password=EXCLUDED.must_change_password,
		view_preferences=EXCLUDED.view_preferences, app_settings=EXCLUDED.app_settings, email_preferences=EXCLUDED.email_preferences,
		updated_at=EXCLUDED.updated_at%s`, pgkit.LiteralSQL(updateWhere)).SQL()

	_, err := r.querier(ctx).Exec(
		ctx, q,
		u.ID, nullString(u.TenantID), u.Email, nullString(u.PasswordHash), u.FullName, u.Status,
		nullString(u.EmployeeID), u.Mobile, u.Position, u.DepartmentName,
		u.HireDate, u.AvatarURL, u.BadgeID, u.Barcode, u.EmployeeNumber,
		u.Address, u.City, u.State, u.ZipCode, u.Country,
		u.EmergencyContactName, u.EmergencyContactPhone, u.EmergencyContactRelation,
		u.Bio, u.SocialLinks, u.Skills, nullString(u.ManagerID), nullString(u.DefaultTenantID), nullString(u.DefaultCompanyID),
		u.InvitationToken, u.InvitationExpires, u.CurrentSession, u.ThemePreferences, u.LayoutSettings,
		u.OnboardingCompleted, u.OnboardingGoal, u.OnboardingCompletedAt, u.OnboardingSkipped, u.OnboardingChecklistDismissed, u.FirstTimeExperienceDismissed,
		nullJSONB(
			u.PageVisits,
		), nullJSONB(u.TableColumns), nullJSONB(u.PosConfig), nullString(u.AppID), u.IsVerified, u.IsService, u.CollaboratorRole,
		u.PasswordResetToken, u.PasswordResetExpires, u.PasswordLastChanged, u.MustChangePassword,
		nullJSONB(u.ViewPreferences), nullJSONB(u.AppSettings), nullJSONB(u.NotificationPreferences),
		u.CreatedAt, u.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert user: %w", err)
	}
	return crud.PublishCreated(rulehooks.Settled(ctx), "User", u.ID, map[string]any{
		"id": u.ID, "tenant_id": u.TenantID, "email": u.Email, "full_name": u.FullName, "status": u.Status,
	})
}

// UpdateMeProfile updates display name and onboarding flags (for PATCH /auth/me).
// JSON preference columns are stored in user_preferences via MergeUserPreferences.
func (r *postgresUserRepository) UpdateMeProfile(
	ctx context.Context,
	userID string,
	displayName string,
	firstTimeExperienceDismissed, onboardingCompleted, onboardingSkipped, onboardingChecklistDismissed *bool,
) error {
	const q = `UPDATE workspace_members SET full_name=$2,
		first_time_experience_dismissed = COALESCE($3::boolean, first_time_experience_dismissed),
		onboarding_completed = COALESCE($4::boolean, onboarding_completed),
		onboarding_skipped = COALESCE($5::boolean, onboarding_skipped),
		onboarding_checklist_dismissed = COALESCE($6::boolean, onboarding_checklist_dismissed),
		updated_at=$7 WHERE id=$1`
	now := time.Now()
	var fte, oc, os, ocd pgtype.Bool
	if firstTimeExperienceDismissed != nil {
		fte = pgtype.Bool{Bool: *firstTimeExperienceDismissed, Valid: true}
	}
	if onboardingCompleted != nil {
		oc = pgtype.Bool{Bool: *onboardingCompleted, Valid: true}
	}
	if onboardingSkipped != nil {
		os = pgtype.Bool{Bool: *onboardingSkipped, Valid: true}
	}
	if onboardingChecklistDismissed != nil {
		ocd = pgtype.Bool{Bool: *onboardingChecklistDismissed, Valid: true}
	}
	_, err := r.querier(ctx).Exec(ctx, q, userID, displayName, fte, oc, os, ocd, now)
	if err != nil {
		return fmt.Errorf("update user profile: %w", err)
	}
	return crud.PublishUpdated(rulehooks.Settled(ctx), "User", userID, nil, map[string]any{
		"id": userID, "full_name": displayName,
	})
}

// UpdateLastLogin stamps the sign-in time of the user who just authenticated.
// Sign-in runs before any tenant scope is set, and RLS would hide the row from
// an unscoped update (it would change nothing, silently): without a scope the
// write bypasses RLS, keyed by the authenticated user's id.
func (r *postgresUserRepository) UpdateLastLogin(ctx context.Context, id string) error {
	const q = `UPDATE workspace_members SET last_login_at = $2 WHERE id = $1`
	if tenant.FromContext(ctx).TenantID == "" {
		ctx = tenant.BypassContext(ctx)
	}
	tag, err := r.querier(ctx).Exec(ctx, q, id, time.Now())
	if err != nil {
		return fmt.Errorf("update last login: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return types.ErrUserNotFound
	}
	return nil
}

// ListByTenant returns users for the given tenant with pagination. limit/offset 0 means default limit 100, offset 0.
// total is the total count of users for the tenant (for pagination UIs).

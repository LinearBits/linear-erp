package repository

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// types.ErrUserNotFound is plugincaps.ErrUserNotFound, so callers of the user
// write port can recognise it.

type postgresUserRepository struct {
	db db.Pool
}

// querier returns the active pgx.Tx if one is in context (e.g. from TxManager.WithTx), otherwise the pool.
func (r *postgresUserRepository) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, r.db)
}

func (r *postgresUserRepository) readQuerier(ctx context.Context) db.DBTX {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	return postgres.Querier(ctx, r.db)
}

func NewUserRepository(pool db.Pool) UserRepository {
	return &postgresUserRepository{db: pool}
}

const userColumns = `id, COALESCE(tenant_id::text,''), email, COALESCE(password_hash,''), COALESCE(full_name,''), COALESCE(status,''), COALESCE(is_active,true),
	COALESCE(employee_id,''), COALESCE(customer_id::text,''), last_login_at, COALESCE(mobile,''), COALESCE(position,''), COALESCE(department_name,''),
	hire_date, COALESCE(avatar_url,''), COALESCE(badge_id,''), COALESCE(barcode,''), COALESCE(employee_number,''),
	COALESCE(address,''), COALESCE(city,''), COALESCE(state,''), COALESCE(zip_code,''), COALESCE(country,''),
	COALESCE(emergency_contact_name,''), COALESCE(emergency_contact_phone,''), COALESCE(emergency_contact_relation,''),
	COALESCE(bio,''), COALESCE(social_links,'{}'), COALESCE(skills,'[]'), COALESCE(manager_id,''), COALESCE(default_tenant_id::text,''), COALESCE(default_company_id,''),
	COALESCE(invitation_token,''), invitation_expires, COALESCE(current_session,'{}'), COALESCE(theme_preferences,'{}'), COALESCE(layout_settings,'{}'),
	onboarding_completed, COALESCE(onboarding_goal,''), onboarding_completed_at, onboarding_skipped, onboarding_checklist_dismissed, first_time_experience_dismissed,
	COALESCE(page_visits,'{}'), COALESCE(table_columns,'{}'), COALESCE(pos_config,'{}'), COALESCE(app_id,''), is_verified, is_service, COALESCE(collaborator_role,''),
	COALESCE(password_reset_token,''), password_reset_expires, password_last_changed, must_change_password,
	COALESCE(view_preferences,'{}'), COALESCE(app_settings,'{}'), COALESCE(email_preferences,'{}'),
	COALESCE(oidc_issuer,''), COALESCE(oidc_subject,''), COALESCE(pos_only, false),
	created_at, updated_at`

func scanUser(row pgx.Row) (*types.User, error) {
	u := &types.User{}
	err := row.Scan(
		&u.ID,
		&u.TenantID,
		&u.Email,
		&u.PasswordHash,
		&u.FullName,
		&u.Status,
		&u.IsActive,
		&u.EmployeeID,
		&u.CustomerID,
		&u.LastLoginAt,
		&u.Mobile,
		&u.Position,
		&u.DepartmentName,
		&u.HireDate,
		&u.AvatarURL,
		&u.BadgeID,
		&u.Barcode,
		&u.EmployeeNumber,
		&u.Address,
		&u.City,
		&u.State,
		&u.ZipCode,
		&u.Country,
		&u.EmergencyContactName,
		&u.EmergencyContactPhone,
		&u.EmergencyContactRelation,
		&u.Bio,
		&u.SocialLinks,
		&u.Skills,
		&u.ManagerID,
		&u.DefaultTenantID,
		&u.DefaultCompanyID,
		&u.InvitationToken,
		&u.InvitationExpires,
		&u.CurrentSession,
		&u.ThemePreferences,
		&u.LayoutSettings,
		&u.OnboardingCompleted,
		&u.OnboardingGoal,
		&u.OnboardingCompletedAt,
		&u.OnboardingSkipped,
		&u.OnboardingChecklistDismissed,
		&u.FirstTimeExperienceDismissed,
		&u.PageVisits,
		&u.TableColumns,
		&u.PosConfig,
		&u.AppID,
		&u.IsVerified,
		&u.IsService,
		&u.CollaboratorRole,
		&u.PasswordResetToken,
		&u.PasswordResetExpires,
		&u.PasswordLastChanged,
		&u.MustChangePassword,
		&u.ViewPreferences,
		&u.AppSettings,
		&u.NotificationPreferences,
		&u.OIDCIssuer,
		&u.OIDCSubject,
		&u.PosOnly,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	return u, err
}

func scanUsers(rows pgx.Rows) ([]types.User, error) {
	var users []types.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

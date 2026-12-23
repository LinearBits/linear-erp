package types

import (
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// User represents an authenticated user. It does not embed BaseModel because users
// are stored in a dedicated auth schema (users table) with tenant scoping via
// user_company_access and related tables. DeletedAt is optional for user soft-delete when enabled.
type User struct {
	ID           string     `json:"id"                      db:"id"`
	TenantID     string     `json:"tenant_id,omitempty"     db:"tenant_id"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"    db:"deleted_at"` // optional soft-delete
	Email        string     `json:"email"                   db:"email"`
	PasswordHash string     `json:"-"                       db:"password_hash"`
	// LinearBitsMember marks a LinearBits member's account in this workspace,
	// signed in to through LinearBits only (see users.linearbits_member).
	LinearBitsMember bool `json:"-" db:"linearbits_member"`
	// PosOnly marks till-only POS staff accounts (PIN/badge on paired
	// terminals only; blocked from ERP back-office login).
	PosOnly     bool       `json:"pos_only,omitempty" db:"pos_only"`
	FullName    string     `json:"full_name,omitempty"     db:"full_name"`
	IsActive    *bool      `json:"is_active,omitempty" db:"is_active"`
	Status      string     `json:"status"                  db:"status"`
	EmployeeID  string     `json:"employee_id,omitempty"   db:"employee_id"`
	CustomerID  string     `json:"customer_id,omitempty"   db:"customer_id"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty" db:"last_login_at"`
	OIDCIssuer  string     `json:"-"                       db:"oidc_issuer"`
	OIDCSubject string     `json:"-"                       db:"oidc_subject"`

	// Contact (Mirrored from Employee)
	Mobile string `json:"mobile,omitempty" db:"mobile"`

	// Employment (Mirrored from Employee)
	Position       string     `json:"position,omitempty"          db:"position"`
	DepartmentName string     `json:"department_name,omitempty"   db:"department_name"`
	HireDate       *time.Time `json:"hire_date,omitempty"         db:"hire_date"`
	EmployeeNumber string     `json:"employee_number,omitempty"   db:"employee_number"`
	ManagerID      string     `json:"manager_id,omitempty"        db:"manager_id"`

	// Identity / Access (Mirrored from Employee for POS integration)
	AvatarURL string `json:"avatar_url,omitempty" db:"avatar_url"`
	BadgeID   string `json:"badge_id,omitempty"   db:"badge_id"`
	Barcode   string `json:"barcode,omitempty"    db:"barcode"`

	// Address
	Address string `json:"address,omitempty"  db:"address"`
	City    string `json:"city,omitempty"     db:"city"`
	State   string `json:"state,omitempty"    db:"state"`
	ZipCode string `json:"zip_code,omitempty" db:"zip_code"`
	Country string `json:"country,omitempty"  db:"country"`

	// Emergency Contact
	EmergencyContactName     string `json:"emergency_contact_name,omitempty"     db:"emergency_contact_name"`
	EmergencyContactPhone    string `json:"emergency_contact_phone,omitempty"    db:"emergency_contact_phone"`
	EmergencyContactRelation string `json:"emergency_contact_relation,omitempty" db:"emergency_contact_relation"`

	// Profile
	Bio         string          `json:"bio,omitempty"          db:"bio"`
	SocialLinks json.RawMessage `json:"social_links,omitempty" db:"social_links"`
	Skills      json.RawMessage `json:"skills,omitempty"       db:"skills"`

	// Multi-tenant / Invitation
	DefaultTenantID   string     `json:"default_tenant_id,omitempty"  db:"default_tenant_id"`
	DefaultCompanyID  string     `json:"default_company_id,omitempty" db:"default_company_id"`
	InvitationToken   string     `json:"-"                            db:"invitation_token"`
	InvitationExpires *time.Time `json:"invitation_expires,omitempty" db:"invitation_expires"`

	// Session & Preferences
	CurrentSession   json.RawMessage `json:"current_session,omitempty"   db:"current_session"`
	ThemePreferences json.RawMessage `json:"theme_preferences,omitempty" db:"theme_preferences"`
	LayoutSettings   json.RawMessage `json:"layout_settings,omitempty"   db:"layout_settings"`

	// Extended (migration 000014): onboarding, app context, preferences
	OnboardingCompleted          *bool           `json:"onboarding_completed,omitempty"            db:"onboarding_completed"`
	OnboardingGoal               string          `json:"onboarding_goal,omitempty"                 db:"onboarding_goal"`
	OnboardingCompletedAt        *time.Time      `json:"onboarding_completed_at,omitempty"         db:"onboarding_completed_at"`
	OnboardingSkipped            *bool           `json:"onboarding_skipped,omitempty"              db:"onboarding_skipped"`
	OnboardingChecklistDismissed *bool           `json:"onboarding_checklist_dismissed,omitempty"  db:"onboarding_checklist_dismissed"`
	FirstTimeExperienceDismissed *bool           `json:"first_time_experience_dismissed,omitempty" db:"first_time_experience_dismissed"`
	PageVisits                   json.RawMessage `json:"page_visits,omitempty"                     db:"page_visits"`
	TableColumns                 json.RawMessage `json:"table_columns,omitempty"                   db:"table_columns"`
	PosConfig                    json.RawMessage `json:"pos_config,omitempty"                      db:"pos_config"`
	AppID                        string          `json:"app_id,omitempty"                          db:"app_id"`
	IsVerified                   *bool           `json:"is_verified,omitempty"                     db:"is_verified"`
	IsService                    *bool           `json:"is_service,omitempty"                      db:"is_service"`
	CollaboratorRole             string          `json:"collaborator_role,omitempty"               db:"collaborator_role"`
	PasswordResetToken           string          `json:"-"                                         db:"password_reset_token"`
	PasswordResetExpires         *time.Time      `json:"password_reset_expires,omitempty"          db:"password_reset_expires"`
	PasswordLastChanged          *time.Time      `json:"password_last_changed,omitempty"           db:"password_last_changed"`
	MustChangePassword           *bool           `json:"must_change_password,omitempty"            db:"must_change_password"`
	ViewPreferences              json.RawMessage `json:"view_preferences,omitempty"                db:"view_preferences"`
	AppSettings                  json.RawMessage `json:"app_settings,omitempty"                    db:"app_settings"`
	NotificationPreferences      json.RawMessage `json:"notification_preferences,omitempty"        db:"email_preferences"`
	SecuritySettings             json.RawMessage `json:"-"                                         db:"-"`
	ProfileSettings              json.RawMessage `json:"profile_settings,omitempty"                db:"-"`
	RoleType                     string          `json:"role_type,omitempty"`
	BaseRoleType                 string          `json:"base_role_type,omitempty" db:"-"`
	ImpersonatorID               string          `json:"impersonator_id,omitempty"                 db:"-"`
	ImpersonatorRole             string          `json:"impersonator_role,omitempty"               db:"-"`
	DeveloperMode                bool            `json:"developer_mode"                            db:"developer_mode"`

	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type UserCompany struct {
	UserID    string `json:"user_id"    db:"user_id"`
	CompanyID string `json:"company_id" db:"company_id"`
	Role      string `json:"role"       db:"role_type"`
	IsDefault bool   `json:"is_default" db:"is_default"`
}

type UserCompanyAccess struct {
	ID        string    `json:"id"                db:"id"`
	UserID    string    `json:"user_id"           db:"user_id"`
	CompanyID string    `json:"company_id"        db:"company_id"`
	RoleID    string    `json:"role_id,omitempty" db:"role_id"`
	RoleType  string    `json:"role_type,omitempty" db:"role_type"`
	IsDefault bool      `json:"is_default"        db:"is_default"`
	CreatedAt time.Time `json:"created_at"        db:"created_at"`
	// WarehouseIDs limits the role to these branches; empty covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty" db:"warehouse_ids"`
}

type CreateUserInput struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	FullName  string `json:"full_name"`
	Role      string `json:"role"` // Used to create user_roles record; not stored on users table
	// Roles are written beside the account, already checked by whoever fills
	// them. Never read from a request body.
	Roles       []plugincaps.CompanyRole `json:"-"`
	EmployeeID  string                   `json:"employee_id"`
	CustomerID  string                   `json:"customer_id"`
	Mobile      string                   `json:"mobile"`
	Position    string                   `json:"position"`
	AvatarURL   string                   `json:"avatar_url"`
	Department  string                   `json:"department_name"`
	EmployeeNum string                   `json:"employee_number"`
	BadgeID     string                   `json:"badge_id"`
	Barcode     string                   `json:"barcode"`
	RoleType    string                   `json:"role_type"`
	// PosRole is the POS terminal role set on the Employee record. When sent,
	// it takes precedence over RoleType for employee.pos_role; sent empty, the
	// employee gets no POS role.
	PosRole  *string `json:"pos_role"`
	HireDate string  `json:"hire_date"`
	// LinearBitsMember creates a LinearBits member's account, which needs no
	// password: it is signed in to through LinearBits. Never read from a
	// request body.
	LinearBitsMember bool `json:"-"`
	// EmailVerified, when set, records whether the email was proven
	// (users.is_verified; false holds password sign-in until it is
	// confirmed). Never read from a request body.
	EmailVerified *bool `json:"-"`
}

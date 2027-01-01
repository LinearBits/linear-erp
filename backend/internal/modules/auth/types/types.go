package types

import (
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type UpdateCurrentUserRequest struct {
	FullName                     string          `json:"full_name"`
	Mobile                       string          `json:"mobile"`
	Position                     string          `json:"position"`
	AvatarURL                    string          `json:"avatar_url"`
	DepartmentName               string          `json:"department_name"`
	ThemePreferences             json.RawMessage `json:"theme_preferences"`
	LayoutSettings               json.RawMessage `json:"layout_settings"`
	CurrentSession               json.RawMessage `json:"current_session"`
	PageVisits                   json.RawMessage `json:"page_visits"`
	TableColumns                 json.RawMessage `json:"table_columns"`
	ViewPreferences              json.RawMessage `json:"view_preferences"`
	AppSettings                  json.RawMessage `json:"app_settings"`
	NotificationPreferences      json.RawMessage `json:"notification_preferences"`
	SecuritySettings             json.RawMessage `json:"security_settings"`
	ProfileSettings              json.RawMessage `json:"profile_settings"`
	PosConfig                    json.RawMessage `json:"pos_config"`
	FirstTimeExperienceDismissed *bool           `json:"first_time_experience_dismissed"`
	OnboardingCompleted          *bool           `json:"onboarding_completed"`
	OnboardingSkipped            *bool           `json:"onboarding_skipped"`
	OnboardingChecklistDismissed *bool           `json:"onboarding_checklist_dismissed"`
}

// CreateUserWithDetailsRequest creates a login (and its employee) for the
// active company. Without a password the account gets a random one and the
// person is emailed a link to choose their own.
type CreateUserWithDetailsRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	FullName  string `json:"full_name"`
	Role      string `json:"role"`
	RoleType  string `json:"role_type"`
	// Roles gives the new account several roles in the company, in place of
	// Role: built-in or custom, each for every branch or for some.
	Roles []plugincaps.CompanyRole `json:"roles,omitempty"`
	// PosRole is the dedicated POS terminal role for the employee (pos_role on Employee record).
	// Not sent, it defaults to RoleType; sent empty ("No POS Access"), the employee gets none.
	PosRole     *string `json:"pos_role"`
	// PosPin optionally sets a 4-8 digit POS till PIN for the newly linked employee in the same step.
	PosPin      string  `json:"pos_pin,omitempty"`
	EmployeeID  string  `json:"employee_id"`
	EmployeeNum string  `json:"employee_number"`
	Mobile      string  `json:"mobile"`
	Position    string  `json:"position"`
	AvatarURL   string  `json:"avatar_url"`
	BadgeID     string  `json:"badge_id"`
	Barcode     string  `json:"barcode"`
	Department  string  `json:"department_name"`
	HireDate    string  `json:"hire_date"`
}

// IsNoRole reports the user editors' "No Access" choice, sent as the role
// "none": it names no role.
func IsNoRole(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "none")
}

// NamedRole is the role a user editor sent, or "" for its "No Access" choice.
func NamedRole(role string) string {
	if IsNoRole(role) {
		return ""
	}
	return role
}

type UpdateUserRequest struct {
	UserID string `json:"user_id"`
	// EmployeeID links the login to an HR employee: absent leaves the link
	// as it is, an id links that employee (unlinking any previous one), and
	// "" unlinks.
	EmployeeID *string `json:"employee_id"`
	CustomerID string  `json:"customer_id"`
	Email      string  `json:"email"`
	Password   string  `json:"password"`
	// CurrentPassword proves a change to the caller's own sign-in email.
	CurrentPassword string `json:"current_password"`
	FullName        string `json:"full_name"`
	Role            string `json:"role"`
	RoleType        string `json:"role_type"`
	// PosRole is the HR employee field that controls POS terminal access and permissions.
	// When sent, it is synced to the linked Employee record's pos_role column; sent
	// empty ("No POS Access"), it removes the employee's till access.
	PosRole        *string        `json:"pos_role"`
	Mobile         string         `json:"mobile"`
	Position       string         `json:"position"`
	AvatarURL      string         `json:"avatar_url"`
	Status         string         `json:"status"`
	DepartmentName string         `json:"department_name"`
	EmployeeNumber string         `json:"employee_number"`
	BadgeID        string         `json:"badge_id"`
	Barcode        string         `json:"barcode"`
	IsSystemUser   *bool          `json:"is_system_user"`
	HireDate       string         `json:"hire_date"`
	Metadata       map[string]any `json:"metadata"`
}

type GetUsersRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Query     string `json:"query"`
	Filters   any    `json:"filters"`
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	// AcrossCompanies lists the members of every company in the tenant, so
	// a tenant administrator can give someone a role in another company.
	AcrossCompanies bool `json:"across_companies"`
}

// UserListFilter selects the users of a tenant: those belonging to CompanyID
// when set, matching Query (email or name, case-insensitive) and Status when
// set.
type UserListFilter struct {
	TenantID  string
	CompanyID string
	Query     string
	Status    string
	Limit     int
	Offset    int
}

type GetPlatformUsersRequest struct {
	Query   string `json:"query"`
	Filters any    `json:"filters"`
	Page    int    `json:"page"`
	Size    int    `json:"size"`
}

type BulkUpdateUserRolesRequest struct {
	Updates []UserRoleUpdate `json:"updates"`
}

type UserRoleUpdate struct {
	UserID   string `json:"user_id"`
	Role     string `json:"role"`
	RoleType string `json:"role_type"`
}

type ValidatePermissionRequest struct {
	Role         string `json:"role"`
	Resource     string `json:"resource"`
	Action       string `json:"action"`
	UserID       string `json:"user_id"`
	Permission   string `json:"permission"`
	ResourceID   string `json:"resource_id"`
	RoleID       string `json:"role_id"`
	BaseRoleType string `json:"base_role_type"`
}

type ValidateSecurityActionRequest struct {
	UserID  string         `json:"user_id"`
	UserIDC string         `json:"userId"`
	Action  string         `json:"action"`
	Context map[string]any `json:"context"`
}

// ApprovalTarget names the operation an approval token will authorize. The
// token is minted for exactly this action (and resource/amount when given), so
// an approval for one void cannot be spent on another sale or another action.
type ApprovalTarget struct {
	ApprovalAction     string   `json:"approval_action"`
	ApprovalResourceID string   `json:"approval_resource_id"`
	ApprovalAmount     *float64 `json:"approval_amount"`
	// ApprovalDiscountPct is how deep a discount cuts, to tell an approver whose
	// own limit is lower before the sale does.
	ApprovalDiscountPct *float64 `json:"approval_discount_pct,omitempty"`
}

type VerifyEmployeePINRequest struct {
	ApprovalTarget
	PIN        string `json:"pin"`
	UserID     string `json:"user_id"`
	EmployeeID string `json:"employee_id"`
	CompanyID  string `json:"company_id"`
	RegisterID string `json:"register_id"`
	// ApproverRoleFilter, when set (e.g. "approver" / "manager_only"), requires the
	// verified employee to actually hold approver authority server-side.
	ApproverRoleFilter string `json:"approver_role_filter"`
}

type VerifyManagerCredentialsRequest struct {
	ApprovalTarget
	Email              string `json:"email"`
	Password           string `json:"password"`
	CompanyID          string `json:"company_id"`
	RegisterID         string `json:"register_id"`          // the till the approval is for
	ApproverRoleFilter string `json:"approver_role_filter"` // "approver" | "manager_only"
	// MFACode is required when the approver's account has MFA enabled.
	MFACode string `json:"mfa_code"`
}

type TrackSessionRequest struct {
	UserID     string `json:"user_id"`
	EmployeeID string `json:"employee_id"`
	SessionID  string `json:"session_id"`
	Action     string `json:"action"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
	RoleType   string `json:"role_type"`
	RoleID     string `json:"role_id"`
	Location   string `json:"location"`
	UserAgent  string `json:"user_agent"`
}

type GetUserRolesRequest struct {
	UserID    string `json:"user_id"`
	UserIDAlt string `json:"userId"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

type AssignUserRoleRequest struct {
	UserID       string  `json:"user_id"`
	RoleType     string  `json:"role_type"`
	RoleID       string  `json:"role_id"`
	TenantID     string  `json:"tenant_id"`
	CompanyID    string  `json:"company_id"`
	Scope        string  `json:"scope,omitempty"`
	IsActive     *bool   `json:"is_active,omitempty"`
	IsDefault    *bool   `json:"is_default,omitempty"`
	Status       *string `json:"status,omitempty"`
	ApprovalNote *string `json:"approval_note,omitempty"`
	ValidFrom    *string `json:"valid_from,omitempty"`
	ExpiresAt    *string `json:"expires_at,omitempty"`
	// WarehouseIDs limits the role to these branches; empty covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

type AssignUserRolesRequest struct {
	Assignments []AssignUserRoleRequest `json:"assignments"`
}

type UpdateUserRoleAssignmentRequest struct {
	AssignmentID string  `json:"assignment_id"`
	RoleType     *string `json:"role_type,omitempty"`
	RoleID       *string `json:"role_id,omitempty"`
	IsActive     *bool   `json:"is_active,omitempty"`
	IsDefault    *bool   `json:"is_default,omitempty"`
	Status       *string `json:"status,omitempty"`
	ApprovalNote *string `json:"approval_note,omitempty"`
	ValidFrom    *string `json:"valid_from,omitempty"`
	ExpiresAt    *string `json:"expires_at,omitempty"`
	// WarehouseIDs, when sent, replaces the branches the role is limited to; an
	// empty list covers every branch.
	WarehouseIDs *[]string `json:"warehouse_ids,omitempty"`
}

type RevokeUserRoleRequest struct {
	AssignmentID string `json:"assignment_id"`
}

type RevokeUserRolesRequest struct {
	AssignmentIDs []string `json:"assignment_ids"`
}

type RevokeUserSessionsRequest struct {
	SessionIDs []string `json:"session_ids"`
}

type GetUsersResponse struct {
	Items []UserRecord `json:"items"`
	Total int64        `json:"total"`
	Page  int          `json:"page"`
	Size  int          `json:"size"`
}

type GetUserRequest struct {
	UserID string `json:"user_id"`
}

type AuthActionResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

func (r AuthActionResponse) IsSuccess() bool {
	return r.Success
}

type UserRecord struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url"`
	Status    string `json:"status"`
}

type UserCompanyRecord struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	Code        string `json:"code,omitempty"`
	Currency    string `json:"currency,omitempty"`
	Timezone    string `json:"timezone,omitempty"`
	Role        string `json:"role"`
	IsDefault   bool   `json:"is_default"`
	IsActive    bool   `json:"is_active"`
	Archived    bool   `json:"archived"`
	// Descriptive fields the companies list shows; read from the same row.
	LegalName string `json:"legal_name,omitempty"`
	City      string `json:"city,omitempty"`
	Country   string `json:"country,omitempty"`
	Email     string `json:"email,omitempty"`
	Phone     string `json:"phone,omitempty"`
	TaxID     string `json:"tax_id,omitempty"`
	LogoURL   string `json:"logo_url,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

type UserRoleRecord struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	RoleType  string `json:"role_type"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	IsActive  bool   `json:"is_active"`
	IsDefault bool   `json:"is_default"`
	// RoleID and RoleName name a custom role built on RoleType.
	RoleID   string `json:"role_id,omitempty"`
	RoleName string `json:"role_name,omitempty"`
	Status   string `json:"status,omitempty"`
	// WarehouseIDs are the branches the role is limited to; none covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

// CreatePosStaffRequest creates a till-only POS employee with PIN/badge access
// and optional location (warehouse) or register restrictions, without granting
// back-office ERP system login. EmployeeID gives the access to somebody who is
// already on the staff list; FullName is then not needed.
type CreatePosStaffRequest struct {
	EmployeeID          string   `json:"employee_id,omitempty"`
	FullName            string   `json:"full_name"`
	PIN                 string   `json:"pin"`
	BadgeID             string   `json:"badge_id,omitempty"`
	POSRole             string   `json:"pos_role,omitempty"` // "cashier" (default), "supervisor", "manager", "pos_admin"
	CompanyID           string   `json:"company_id,omitempty"`
	AllowedWarehouseIDs []string `json:"allowed_warehouse_ids,omitempty"`
	AllowedRegisterIDs  []string `json:"allowed_register_ids,omitempty"`
}

// CreatePosStaffResponse returns the newly created POS-only staff record.
type CreatePosStaffResponse struct {
	EmployeeID          string   `json:"employee_id"`
	UserID              string   `json:"user_id"`
	FullName            string   `json:"full_name"`
	POSRole             string   `json:"pos_role"`
	BadgeID             string   `json:"badge_id,omitempty"`
	AllowedWarehouseIDs []string `json:"allowed_warehouse_ids,omitempty"`
	AllowedRegisterIDs  []string `json:"allowed_register_ids,omitempty"`
	PosOnly             bool     `json:"pos_only"`
}

// UpdatePosStaffRequest changes what one person may do at the till. A field
// left out stays as it is; an empty badge or list clears it.
type UpdatePosStaffRequest struct {
	EmployeeID          string    `json:"employee_id"`
	POSRole             *string   `json:"pos_role,omitempty"`
	BadgeID             *string   `json:"badge_id,omitempty"`
	AllowedWarehouseIDs *[]string `json:"allowed_warehouse_ids,omitempty"`
	AllowedRegisterIDs  *[]string `json:"allowed_register_ids,omitempty"`
}

// RemovePosStaffRequest takes away one person's till sign-in.
type RemovePosStaffRequest struct {
	EmployeeID string `json:"employee_id"`
}

package plugincaps

import (
	"context"
	"time"
)

// Capabilities through which the people suite (hr) shares the employee
// records linked to user accounts. The kernel (auth, system, platformadmin)
// and the POS till read and seed employees through them instead of querying
// the employees table.
const (
	CapHRAccounts  = "hr.accounts"
	CapHRTillStaff = "hr.till_staff"
	CapHRTillClock = "hr.till_clock"
)

// ---------------------------------------------------------------------------
// hr.accounts
// ---------------------------------------------------------------------------

// EmployeeIdentity is the name and email an employee record gives the account
// or session it is linked to.
type EmployeeIdentity struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

// EmployeeIdentityQuery selects the live (not deleted, not archived) employees
// of one company whose id or linked user id is one of OwnerIDs.
type EmployeeIdentityQuery struct {
	TenantID  string
	CompanyID string
	OwnerIDs  []string
	// EmployeeID and CreatedBy narrow the employees to the caller's data
	// scope (only their own record, only the records they created); "" is no
	// limit.
	EmployeeID string
	CreatedBy  string
}

// OwnerEmployee is the workspace owner a new company gives an employee record,
// so they can sign in at the till.
type OwnerEmployee struct {
	TenantID  string
	CompanyID string
	UserID    string
	Email     string
	FullName  string
	// PINHash is the bcrypt hash of the owner's till PIN; "" sets none.
	PINHash string
	// LinkedEmployeeID is the employee record the account already links to
	// (users.employee_id), possibly in another company.
	LinkedEmployeeID string
}

// HRAccountsPort is provided by hr.
type HRAccountsPort interface {
	// EmployeeIdentities returns the employees q selects, ordered by id.
	EmployeeIdentities(ctx context.Context, q EmployeeIdentityQuery) ([]EmployeeIdentity, error)
	// ClearAccountCredentials clears the POS PIN and badge of the employees
	// linked to a deleted account: those whose user is userID or whose id is
	// employeeID, within tenantID ("" is every tenant).
	ClearAccountCredentials(ctx context.Context, tenantID, userID, employeeID string) error
	// ActiveEmployeeCounts counts the live, active employees of every tenant,
	// keyed by tenant id. The caller's context decides whose rows it may read.
	ActiveEmployeeCounts(ctx context.Context) (map[string]int64, error)
	// EnsureOwnerEmployee gives the owner a live employee record in the
	// company, also when their account already links to one in another
	// company (an employee belongs to one company). An existing record gets
	// the PIN hash when it has none. created reports a new record; the caller
	// links it to an account that links to none.
	EnsureOwnerEmployee(ctx context.Context, owner OwnerEmployee) (employeeID string, created bool, err error)
	// AccountEmployments lists the live employee records of one account in a
	// tenant, one per company: those linked to userID, and linkedEmployeeID
	// (the account's own link, users.employee_id) when it is live.
	AccountEmployments(ctx context.Context, tenantID, userID, linkedEmployeeID string) ([]AccountEmployment, error)
}

// AccountEmployment is one company's employee record of an account.
type AccountEmployment struct {
	ID               string
	CompanyID        string
	EmploymentStatus string
	// Over is set once the record's last working day has passed.
	Over bool
}

// ---------------------------------------------------------------------------
// hr.till_staff
// ---------------------------------------------------------------------------

// TillStaffRecord is an employee record that may sign in at a till: live,
// active, linked to a user account, and not past its last working day. PINHash is the bcrypt hash of the POS
// PIN; it never leaves the server. A field the record leaves unset is "",
// except EmploymentStatus, which is then "active".
type TillStaffRecord struct {
	ID                  string     `json:"id"`
	UserID              string     `json:"user_id"`
	TenantID            string     `json:"tenant_id"`
	CompanyID           string     `json:"company_id"`
	FullName            string     `json:"full_name"`
	POSRole             string     `json:"pos_role"`
	PINHash             string     `json:"pos_pin_hash"`
	BadgeID             string     `json:"badge_id"`
	EmploymentStatus    string     `json:"employment_status"`
	AllowedWarehouseIDs []string   `json:"allowed_warehouse_ids,omitempty"`
	AllowedRegisterIDs  []string   `json:"allowed_register_ids,omitempty"`
	LastPOSLoginAt      *time.Time `json:"last_pos_login_at,omitempty"`
	// AccessEndsAt is when the last working day of somebody who is leaving
	// ends for the company; nil for everyone else.
	AccessEndsAt *time.Time `json:"access_ends_at,omitempty"`
}

// TillStaffQuery selects the till staff of a tenant, narrowed to one company
// and one account when those are set.
type TillStaffQuery struct {
	TenantID  string
	CompanyID string
	UserID    string
}

// HRTillStaffPort is provided by hr.
type HRTillStaffPort interface {
	TillStaff(ctx context.Context, q TillStaffQuery) ([]TillStaffRecord, error)
	// UserIDByBadge returns the account linked to the live employee holding
	// badgeID in the company; "" when there is none.
	UserIDByBadge(ctx context.Context, tenantID, companyID, badgeID string) (string, error)
	// UserIDByPINFingerprint returns the account linked to the live employee
	// whose company-scoped PIN fingerprint is one of fingerprints (one PIN
	// under each server key); "" when there is none, or more than one.
	UserIDByPINFingerprint(ctx context.Context, tenantID, companyID string, fingerprints []string) (string, error)
	// RecordTillSignIn notes that the employee signed in at a till now.
	RecordTillSignIn(ctx context.Context, tenantID, employeeID string) error
}

// ---------------------------------------------------------------------------
// hr.till_clock
// ---------------------------------------------------------------------------

// TillClock clocks an employee in ("in") or out ("out") at a register. The
// caller has proved who the person is, and ctx carries their scope.
type TillClock struct {
	EmployeeID string
	RegisterID string
	Action     string
}

// TillClocked is the shift the clock opened or closed.
type TillClocked struct {
	ClockIn  time.Time
	ClockOut *time.Time
}

// HRTillClockPort is provided by hr.
type HRTillClockPort interface {
	ClockAtTill(ctx context.Context, req TillClock) (TillClocked, error)
}

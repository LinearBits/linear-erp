package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Employee struct {
	store.BaseModel
	UserID           string     `json:"user_id"                     db:"user_id"`
	EmployeeNumber   string     `json:"employee_number"             db:"employee_number"`
	FullName         string     `json:"full_name"                   db:"full_name"`
	FirstName        string     `json:"first_name"                  db:"first_name"`
	LastName         string     `json:"last_name"                   db:"last_name"`
	Email            string     `json:"email"                       db:"email"`
	Phone            string     `json:"phone"                       db:"phone"`
	Mobile           string     `json:"mobile"                      db:"mobile"`
	DepartmentID     string     `json:"department_id"               db:"department_id"`
	JobTitle         string     `json:"job_title"                   db:"job_title"`
	ManagerID        string     `json:"manager_id"                  db:"manager_id"`
	EmploymentType   string     `json:"employment_type"             db:"employment_type"`
	EmploymentStatus string     `json:"employment_status"           db:"employment_status"`
	Salary           float64    `json:"salary"                      db:"salary"`
	Currency         string     `json:"currency"                    db:"currency"`
	POSRole          string     `json:"pos_role"                    db:"pos_role"`
	PosPinHash       string     `json:"-"                           db:"pos_pin_hash"`
	BadgeID          string     `json:"badge_id"                    db:"badge_id"`
	Barcode          string     `json:"barcode"                     db:"barcode"`
	LastPosLoginAt   *time.Time `json:"last_pos_login_at,omitempty" db:"last_pos_login_at"`
	HourlyRate       *float64   `json:"hourly_rate,omitempty"       db:"hourly_rate"`
	IsSystemUser     bool       `json:"is_system_user"              db:"is_system_user"`
	IsTenantAdmin    bool       `json:"is_tenant_admin"             db:"is_tenant_admin"`
	Tags             []string   `json:"tags"                        db:"tags"`
	Notes            string     `json:"notes"                       db:"notes"`

	// HasPIN reports that a POS PIN is set, so the person can sign in at a
	// terminal and approve at a till. The hash itself never leaves the server.
	HasPIN bool `json:"has_pin" db:"-"`
	// TillOnly reports an account made for the till: no ERP sign-in, and its
	// role is set with the till staff rather than under People.
	TillOnly bool `json:"till_only" db:"-"`
	// Roles are the roles the person's account holds in the company.
	Roles []plugincaps.CompanyRole `json:"roles" db:"-"`
	// IsYou marks the person asking: nobody manages their own till access.
	IsYou bool `json:"is_you" db:"-"`
	// PINLockedUntil is set while repeated wrong PINs keep the person out.
	PINLockedUntil *time.Time `json:"pin_locked_until,omitempty" db:"-"`
	// The locations and registers the person may work; empty is all of them.
	AllowedWarehouseIDs []string `json:"allowed_warehouse_ids" db:"allowed_warehouse_ids"`
	AllowedRegisterIDs  []string `json:"allowed_register_ids"  db:"allowed_register_ids"`
}

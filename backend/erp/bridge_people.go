package erp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

type (
	MemberRecord        = erpcontract.MemberRecord
	PersonWorkspace     = erpcontract.PersonWorkspace
	PersonRef           = erpcontract.PersonRef
	PersonAccount       = erpcontract.PersonAccount
	AdministeredCompany = erpcontract.AdministeredCompany
)

// WorkspacePresenceForEmail lists the workspaces the member with this
// verified email can open, each with its linked employee and customer
// records. The records of every workspace are read in one query.
func (r *Runtime) WorkspacePresenceForEmail(ctx context.Context, email string) ([]PersonWorkspace, error) {
	workspaces, err := r.ListWorkspacesForEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	out := make([]PersonWorkspace, 0, len(workspaces))
	userIDs := make([]string, 0, len(workspaces))
	for _, ws := range workspaces {
		out = append(out, PersonWorkspace{WorkspaceSummary: ws, Employees: []MemberRecord{}, Customers: []MemberRecord{}})
		userIDs = append(userIDs, ws.ERPUserID)
	}
	if len(userIDs) == 0 {
		return out, nil
	}
	employees, customers, err := r.memberRecords(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if recs := employees[out[i].ERPUserID]; recs != nil {
			out[i].Employees = recs
		}
		if recs := customers[out[i].ERPUserID]; recs != nil {
			out[i].Customers = recs
		}
	}
	return out, nil
}

// memberRecords reads the employee and customer records linked to each
// account, in either direction (the account names the record, or the record
// names the account), within the account's own workspace.
func (r *Runtime) memberRecords(ctx context.Context, userIDs []string) (employees, customers map[string][]MemberRecord, err error) {
	employees = map[string][]MemberRecord{}
	customers = map[string][]MemberRecord{}
	if r == nil || r.app == nil || r.app.DBPool() == nil || len(userIDs) == 0 {
		return employees, customers, nil
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT 'employee', u.id, e.id, COALESCE(e.company_id, ''), COALESCE(c.name, ''),
		       COALESCE(NULLIF(e.full_name, ''), btrim(COALESCE(e.first_name, '') || ' ' || COALESCE(e.last_name, '')), ''),
		       COALESCE(e.employment_status, '')
		  FROM users u
		  JOIN employees e
		    ON e.tenant_id = u.tenant_id
		   AND (e.user_id = u.id OR e.id = u.employee_id)
		   AND e.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = e.company_id
		 WHERE u.id = ANY($1::text[])
		UNION ALL
		SELECT 'customer', u.id, cu.id, COALESCE(cu.company_id, ''), COALESCE(c.name, ''),
		       COALESCE(cu.full_name, ''), COALESCE(cu.status, '')
		  FROM users u
		  JOIN customers cu
		    ON cu.tenant_id = u.tenant_id
		   AND (cu.user_id = u.id OR cu.id = u.customer_id)
		   AND cu.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = cu.company_id
		 WHERE u.id = ANY($1::text[])
		 ORDER BY 1, 2, 5, 3`, userIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("erp member records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, userID string
		var rec MemberRecord
		if err := rows.Scan(&kind, &userID, &rec.ID, &rec.CompanyID, &rec.CompanyName, &rec.Name, &rec.Status); err != nil {
			return nil, nil, fmt.Errorf("erp scan member record: %w", err)
		}
		if kind == "employee" {
			employees[userID] = append(employees[userID], rec)
		} else {
			customers[userID] = append(customers[userID], rec)
		}
	}
	return employees, customers, rows.Err()
}

// AccountsForPeople finds, in one query, the workspace accounts of each
// LinearBits account: those linked to its profile, else an unlinked account
// under its verified email. Results are keyed by profile ID.
func (r *Runtime) AccountsForPeople(ctx context.Context, refs []PersonRef) (map[string][]PersonAccount, error) {
	out := map[string][]PersonAccount{}
	if r == nil || r.app == nil || r.app.DBPool() == nil || len(refs) == 0 {
		return out, nil
	}
	profileIDs := make([]string, 0, len(refs))
	emails := make([]string, 0, len(refs))
	for _, ref := range refs {
		if nullableUUID(ref.ProfileID) == nil {
			continue
		}
		profileIDs = append(profileIDs, strings.TrimSpace(ref.ProfileID))
		emails = append(emails, normalizeEmail(ref.VerifiedEmail))
	}
	if len(profileIDs) == 0 {
		return out, nil
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT ref.profile_id::text,
		       u.id,
		       u.tenant_id::text,
		       COALESCE(t.name, ''),
		       COALESCE(u.status, 'active'),
		       CASE WHEN u.pad_profile_id = ref.profile_id THEN 'profile' ELSE 'email' END,
		       COALESCE(u.employee_id, ''),
		       COALESCE(u.customer_id, '')
		  FROM UNNEST($1::uuid[], $2::text[]) AS ref(profile_id, email)
		  JOIN users u
		    ON u.deleted_at IS NULL
		   AND NOT u.is_platform_operator
		   AND u.tenant_id IS NOT NULL
		   AND (u.pad_profile_id = ref.profile_id
		        OR (u.pad_profile_id IS NULL AND ref.email <> '' AND lower(u.email) = ref.email))
		  JOIN tenants t ON t.id = u.tenant_id AND t.deleted_at IS NULL
		 ORDER BY 1, 4, 2`, profileIDs, emails)
	if err != nil {
		return nil, fmt.Errorf("erp accounts for people: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var profileID string
		var a PersonAccount
		if err := rows.Scan(&profileID, &a.ERPUserID, &a.TenantID, &a.TenantName, &a.Status,
			&a.LinkSource, &a.EmployeeID, &a.CustomerID); err != nil {
			return nil, fmt.Errorf("erp scan person account: %w", err)
		}
		out[profileID] = append(out[profileID], a)
	}
	return out, rows.Err()
}

// AdministersRole reports whether an ERP role administers what it is held on.
func AdministersRole(role string) bool {
	return erpcontract.AdministersRole(role)
}

// recruitmentPluginID is the Applicant Tracking module.
const recruitmentPluginID = "recruitment"

// pluginEnabled reports whether a module is on for a tenant, by the ERP's own
// enablement rule; an unknown answer is off.
func (r *Runtime) pluginEnabled(ctx context.Context, tenantID, pluginID string) bool {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil || r.app.ModuleServices().Deps.PluginEnabled == nil {
		return false
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	return r.app.ModuleServices().Deps.IsPluginEnabled(scoped, tenantID, pluginID)
}

// AdministeredCompanies lists the companies the member with this verified
// email administers: their role there (the company grant, else the
// workspace role) is an administrator's. It is what links a Jobs employer to
// a workspace.
func (r *Runtime) AdministeredCompanies(ctx context.Context, email string) ([]AdministeredCompany, error) {
	workspaces, err := r.ListWorkspacesForEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	out := make([]AdministeredCompany, 0)
	for _, ws := range workspaces {
		recruitment := false
		checked := false
		for _, c := range ws.Companies {
			role := c.Role
			if strings.TrimSpace(role) == "" {
				role = ws.Role
			}
			if !AdministersRole(role) {
				continue
			}
			if !checked {
				recruitment, checked = r.pluginEnabled(ctx, ws.TenantID, recruitmentPluginID), true
			}
			out = append(out, AdministeredCompany{
				TenantID:           ws.TenantID,
				TenantName:         ws.TenantName,
				CompanyID:          c.ID,
				CompanyName:        c.Name,
				Role:               role,
				RecruitmentEnabled: recruitment,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TenantName != out[j].TenantName {
			return out[i].TenantName < out[j].TenantName
		}
		return out[i].CompanyName < out[j].CompanyName
	})
	return out, nil
}

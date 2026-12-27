//go:build integration

package erp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

type capturedEvent struct{ eventType, tenantID, entityID string }

// openHookedRuntime boots the embedded ERP as Linear Pad mounts it, recording
// the domain events it hands to Pad.
func openHookedRuntime(ctx context.Context, t *testing.T) (*Runtime, *pgxpool.Pool, func() []capturedEvent) {
	t.Helper()
	pool := testutil.OpenIntegrationPool(t, ctx)
	dsn := os.Getenv("INTEGRATION_DATABASE_URL")
	if os.Getenv("JWT_SECRET") == "" {
		t.Setenv("ALLOW_EPHEMERAL_JWT", "1")
	}
	if os.Getenv("APP_ENCRYPTION_KEY") == "" {
		t.Setenv("APP_ENCRYPTION_KEY", strings.Repeat("5a", 32))
	}
	var mu sync.Mutex
	var seen []capturedEvent
	rt, err := Open(ctx, Options{
		AppEnv:           "development",
		DatabaseURL:      dsn,
		OwnerDatabaseURL: dsn,
		AllowedOrigins:   []string{testOrigin},
		SharedDBPool:     pool,
		PadSessionResolver: func(_ context.Context, r *http.Request) (*PadIdentity, int, string) {
			email := strings.TrimSpace(r.Header.Get("X-Test-Pad-Email"))
			if email == "" {
				return nil, http.StatusUnauthorized, "missing session"
			}
			return &PadIdentity{Email: email, DisplayName: email, EmailVerified: true}, 0, ""
		},
		DomainEventHook: func(_ context.Context, eventType, tenantID, _ string, entityID string) {
			mu.Lock()
			seen = append(seen, capturedEvent{eventType, tenantID, entityID})
			mu.Unlock()
		},
	})
	require.NoError(t, err, "open ERP runtime")
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	return rt, pool, func() []capturedEvent {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedEvent(nil), seen...)
	}
}

func erpCall(t *testing.T, rt *Runtime, method, path, email, tenantID, companyID string, body any) (int, map[string]any) {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		require.NoError(t, err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Pad-Email", email)
	req.Header.Set("X-Tenant-ID", tenantID)
	req.Header.Set("X-Company-ID", companyID)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	rt.Handler().ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func enableRecruitment(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID string) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		INSERT INTO tenant_modules (id, tenant_id, module_code, enabled, status, created_at, updated_at)
		VALUES ($1, $2::uuid, 'recruitment', true, 'active', now(), now())`, uuid.NewString(), tenantID)
	require.NoError(t, err)
}

func countRows(ctx context.Context, t *testing.T, pool *pgxpool.Pool, table, tenantID, externalID string) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM `+table+`
		WHERE tenant_id = $1::uuid AND external_source = 'linear_jobs' AND external_id = $2`,
		tenantID, externalID).Scan(&n))
	return n
}

// TestJobsHiringMirror drives the runtime methods Jobs mirrors through: only an
// administrator's companies are offered, postings and applications upsert
// once per Jobs ID, a hire made by the ERP's own hireApplicant is reported
// to Pad as an event and found again by the reconcile query, and a later
// mirror never undoes it.
func TestJobsHiringMirror(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	rt, pool, events := openHookedRuntime(ctx, t)

	adminEmail := uniqueEmail("hiring-admin")
	owned, err := provision(ctx, rt, adminEmail, "Gamma Hiring")
	require.NoError(t, err)

	t.Run("only administrators are offered a company", func(t *testing.T) {
		companies, err := rt.AdministeredCompanies(ctx, adminEmail)
		require.NoError(t, err)
		require.Len(t, companies, 1)
		require.Equal(t, owned.TenantID, companies[0].TenantID)
		require.Equal(t, owned.CompanyID, companies[0].CompanyID)
		require.True(t, AdministersRole(companies[0].Role), companies[0].Role)
		require.False(t, companies[0].RecruitmentEnabled, "a new workspace has not turned Applicant Tracking on")

		enableRecruitment(ctx, t, pool, owned.TenantID)
		require.Eventually(t, func() bool {
			companies, err := rt.AdministeredCompanies(ctx, adminEmail)
			return err == nil && len(companies) == 1 && companies[0].RecruitmentEnabled
		}, 30*time.Second, 500*time.Millisecond, "turning Applicant Tracking on is reported")

		managerEmail := uniqueEmail("hiring-manager")
		inv := seedInvitation(ctx, t, pool, managerEmail, owned.TenantID, owned.CompanyID, "manager", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: managerEmail, InvitationID: inv})
		require.NoError(t, err)
		managed, err := rt.AdministeredCompanies(ctx, managerEmail)
		require.NoError(t, err)
		require.Empty(t, managed, "a manager does not administer the company")
	})

	postingExt, submissionExt := uuid.NewString(), uuid.NewString()
	posting := JobsPostingMirror{
		TenantID: owned.TenantID, CompanyID: owned.CompanyID, ExternalID: postingExt,
		Title: "Head Barista", Description: "Run the bar.", Location: "Cairo",
		EmploymentType: "temporary", Status: "active", Currency: "egp",
	}
	application := JobsApplicationMirror{
		TenantID: owned.TenantID, CompanyID: owned.CompanyID, ExternalID: submissionExt,
		PostingExternalID: postingExt, CandidateName: "Salma Nabil", CandidateEmail: uniqueEmail("candidate"),
		ApplicantURL: "/jobs/employer/candidates?applicant=" + submissionExt, Status: "applied",
		AppliedOn: time.Now().UTC(),
	}
	var applicationID string

	t.Run("postings and applications upsert once per Jobs ID", func(t *testing.T) {
		first, err := rt.UpsertJobsPosting(ctx, posting)
		require.NoError(t, err)
		again, err := rt.UpsertJobsPosting(ctx, posting)
		require.NoError(t, err)
		require.Equal(t, first, again)
		require.Equal(t, 1, countRows(ctx, t, pool, "job_postings", owned.TenantID, postingExt))
		var employment, currency string
		require.NoError(t, pool.QueryRow(ctx, `SELECT employment_type, currency FROM job_postings WHERE id = $1`, first).
			Scan(&employment, &currency))
		require.Equal(t, "contract", employment)
		require.Equal(t, "EGP", currency)

		created, err := rt.UpsertJobsApplication(ctx, application)
		require.NoError(t, err)
		require.True(t, created.Created)
		moved := application
		moved.Status = "offer"
		updated, err := rt.UpsertJobsApplication(ctx, moved)
		require.NoError(t, err)
		require.False(t, updated.Created)
		require.Equal(t, created.ApplicationID, updated.ApplicationID)
		require.Equal(t, "offer", updated.Status)
		require.Equal(t, 1, countRows(ctx, t, pool, "job_applications", owned.TenantID, submissionExt))
		applicationID = created.ApplicationID
		var told string
		require.NoError(t, pool.QueryRow(ctx, `SELECT string_agg(concat_ws(' ', payload_json->>'record_change', payload_json->>'candidate_email', payload_json->>'old_status', payload_json->>'status'), ', ' ORDER BY created_at)
			FROM event_outbox WHERE tenant_id = $1 AND entity_id = $2`, owned.TenantID, applicationID).Scan(&told))
		require.Equal(t, "created "+application.CandidateEmail+" applied, updated "+application.CandidateEmail+" applied offer", told,
			"a workflow reads the whole application")

		orphan := application
		orphan.ExternalID, orphan.PostingExternalID = uuid.NewString(), uuid.NewString()
		_, err = rt.UpsertJobsApplication(ctx, orphan)
		require.ErrorIs(t, err, ErrJobsPostingNotMirrored)

		hired := application
		hired.Status = "hired"
		_, err = rt.UpsertJobsApplication(ctx, hired)
		require.Error(t, err, "a mirror never sets hired")
	})

	otherCompanyID := "hiring-alt-" + uuid.NewString()
	t.Run("the external posting and submission retain their company and relationship", func(t *testing.T) {
		testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, owned.TenantID, otherCompanyID, "Gamma Hiring", "Other Hiring Company")
		otherCompany := posting
		otherCompany.CompanyID = otherCompanyID
		otherCompany.Title = "Wrong company"
		_, err := rt.UpsertJobsPosting(ctx, otherCompany)
		require.Error(t, err)

		misdirected := application
		misdirected.CompanyID = otherCompanyID
		_, err = rt.UpsertJobsApplication(ctx, misdirected)
		require.ErrorIs(t, err, ErrJobsPostingNotMirrored)

		anotherPosting := posting
		anotherPosting.ExternalID = uuid.NewString()
		_, err = rt.UpsertJobsPosting(ctx, anotherPosting)
		require.NoError(t, err)
		misdirected = application
		misdirected.PostingExternalID = anotherPosting.ExternalID
		misdirected.Status = "rejected"
		_, err = rt.UpsertJobsApplication(ctx, misdirected)
		require.ErrorContains(t, err, "another posting")

		var storedStatus string
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM job_applications WHERE id = $1`, applicationID).Scan(&storedStatus))
		require.Equal(t, "offer", storedStatus)
	})

	t.Run("dates stay on the company calendar and closed postings keep their imported history", func(t *testing.T) {
		_, err := pool.Exec(ctx, `UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, owned.CompanyID)
		require.NoError(t, err)
		postedAt := time.Date(2026, 11, 29, 22, 15, 0, 0, time.UTC)
		p := posting
		p.ExternalID, p.Status, p.Posted = uuid.NewString(), "inactive", &postedAt
		postingID, err := rt.UpsertJobsPosting(ctx, p)
		require.NoError(t, err)
		a := application
		a.ExternalID, a.PostingExternalID = uuid.NewString(), p.ExternalID
		a.CandidateEmail, a.Status = "Candidate@example.com", "rejected"
		a.AppliedOn = time.Date(2026, 11, 30, 22, 15, 0, 0, time.UTC)
		applied, err := rt.UpsertJobsApplication(ctx, a)
		require.NoError(t, err)
		require.Equal(t, "rejected", applied.Status)
		var postedDate, appliedDate, email string
		require.NoError(t, pool.QueryRow(ctx, `SELECT posted_date::text FROM job_postings WHERE id = $1`, postingID).Scan(&postedDate))
		require.NoError(t, pool.QueryRow(ctx, `SELECT applied_date::text, candidate_email FROM job_applications WHERE id = $1`, applied.ApplicationID).Scan(&appliedDate, &email))
		require.Equal(t, "2026-11-30", postedDate)
		require.Equal(t, "2026-12-01", appliedDate)
		require.Equal(t, "candidate@example.com", email)
	})

	t.Run("the ERP's hire reaches Pad and the reconcile finds it", func(t *testing.T) {
		code, body := erpCall(t, rt, http.MethodGet, "/api/v1/entities/JobApplication/"+applicationID,
			adminEmail, owned.TenantID, owned.CompanyID, nil)
		require.Equal(t, http.StatusOK, code, "%v", body)
		record, _ := body["data"].(map[string]any)
		if record == nil {
			record = body
		}
		require.Equal(t, "linear_jobs", record["external_source"], "the entity API shows where the application came from")
		require.Equal(t, submissionExt, record["external_id"])

		code, body = erpCall(t, rt, http.MethodPost, "/api/v1/functions/hireApplicant",
			adminEmail, owned.TenantID, owned.CompanyID, map[string]any{"id": applicationID})
		require.Equal(t, http.StatusOK, code, "hireApplicant: %v", body)

		require.Eventually(t, func() bool {
			for _, ev := range events() {
				if ev.entityID == applicationID && ev.tenantID == owned.TenantID && ev.eventType == "entity.status_changed" {
					return true
				}
			}
			return false
		}, 30*time.Second, 200*time.Millisecond, "the hire is handed to Pad as entity.status_changed")

		externalID, hired, err := rt.JobsApplicationForEvent(ctx, owned.TenantID, applicationID)
		require.NoError(t, err)
		require.Equal(t, submissionExt, externalID)
		require.True(t, hired)

		found, err := rt.HiredJobsApplications(ctx, owned.TenantID, []string{submissionExt, uuid.NewString()})
		require.NoError(t, err)
		require.Equal(t, []string{submissionExt}, found)

		found, err = rt.HiredJobsApplicationsForCompany(ctx, owned.TenantID, owned.CompanyID, []string{submissionExt})
		require.NoError(t, err)
		require.Equal(t, []string{submissionExt}, found)

		for _, companyID := range []string{otherCompanyID, ""} {
			found, err = rt.HiredJobsApplicationsForCompany(ctx, owned.TenantID, companyID, []string{submissionExt})
			require.NoError(t, err)
			require.Empty(t, found, "the application must be mirrored to the specified company")
		}

		externalID, companyID, hired, err := rt.JobsApplicationCompanyForEvent(ctx, owned.TenantID, applicationID)
		require.NoError(t, err)
		require.Equal(t, submissionExt, externalID)
		require.Equal(t, owned.CompanyID, companyID)
		require.True(t, hired)

		other, _, err := rt.JobsApplicationForEvent(ctx, owned.TenantID, uuid.NewString())
		require.NoError(t, err)
		require.Empty(t, other, "a record that mirrors nothing resolves to no submission")

		again := application
		again.Status = "rejected"
		kept, err := rt.UpsertJobsApplication(ctx, again)
		require.NoError(t, err)
		require.Equal(t, "hired", kept.Status, "a later mirror leaves the hire alone")
	})
}

// TestMemberRecordsLinkWithinTheirWorkspace: an employee or customer created
// with a member's email is linked to the member's account in that workspace
// only, and the member's presence lists both records.
func TestMemberRecordsLinkWithinTheirWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)

	email := uniqueEmail("member")
	owned, err := provision(ctx, rt, email, "Delta Linking")
	require.NoError(t, err)
	var ownerEmployee string
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(employee_id, '') FROM workspace_members WHERE id = $1`, owned.ERPUserID).Scan(&ownerEmployee))

	staffEmail := uniqueEmail("staff")
	inv := seedInvitation(ctx, t, pool, staffEmail, owned.TenantID, owned.CompanyID, "manager", time.Now().Add(time.Hour))
	joined, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: staffEmail, InvitationID: inv})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE workspace_members SET employee_id = NULL WHERE id = $1`, joined.ERPUserID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DELETE FROM employees WHERE tenant_id = $1::uuid AND (user_id = $2 OR lower(email) = $3)`,
		owned.TenantID, joined.ERPUserID, staffEmail)
	require.NoError(t, err)

	otherTenant, otherCompany := newWorkspace(ctx, t, pool, "Elsewhere Ltd")

	employeeID, foreignEmployee := uuid.NewString(), uuid.NewString()
	for _, row := range []struct{ id, tenant, company string }{
		{employeeID, owned.TenantID, owned.CompanyID},
		{foreignEmployee, otherTenant, otherCompany},
	} {
		_, err := pool.Exec(ctx, `
			INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, email, employment_status)
			VALUES ($1, $2::uuid, $3, 'Staff', 'Member', 'Staff Member', $4, 'active')`,
			row.id, row.tenant, row.company, staffEmail)
		require.NoError(t, err)
	}
	customerID := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO customers (id, tenant_id, company_id, full_name, email, status)
		VALUES ($1, $2::uuid, $3, 'Staff Member', $4, 'active')`,
		customerID, owned.TenantID, owned.CompanyID, staffEmail)
	require.NoError(t, err)

	var linkedUser, foreignUser, userEmployee, userCustomer, customerUser string
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM employees WHERE id = $1`, employeeID).Scan(&linkedUser))
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM employees WHERE id = $1`, foreignEmployee).Scan(&foreignUser))
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(employee_id, ''), COALESCE(customer_id, '') FROM workspace_members WHERE id = $1`,
		joined.ERPUserID).Scan(&userEmployee, &userCustomer))
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM customers WHERE id = $1`, customerID).Scan(&customerUser))
	require.Equal(t, joined.ERPUserID, linkedUser, "the employee is linked to the member's account")
	require.Equal(t, employeeID, userEmployee, "and the account to the employee")
	require.Empty(t, foreignUser, "never across workspaces")
	require.Equal(t, joined.ERPUserID, customerUser)
	require.Equal(t, customerID, userCustomer)

	branch := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, owned.TenantID, branch, "Delta Linking", "Delta Branch")
	branchEmployee := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO employees (id, tenant_id, company_id, first_name, full_name, email, employment_status)
		VALUES ($1, $2::uuid, $3, 'Owner', 'Owner At Branch', $4, 'active')`,
		branchEmployee, owned.TenantID, branch, email)
	require.NoError(t, err)
	var ownerAfter, branchUser string
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(employee_id, '') FROM workspace_members WHERE id = $1`, owned.ERPUserID).Scan(&ownerAfter))
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM employees WHERE id = $1`, branchEmployee).Scan(&branchUser))
	require.Equal(t, owned.ERPUserID, branchUser, "the branch's employee record is the owner's")
	require.NotEmpty(t, ownerEmployee)
	require.Equal(t, ownerEmployee, ownerAfter, "the account keeps the employee record it already had")

	presence, err := rt.WorkspacePresenceForEmail(ctx, staffEmail)
	require.NoError(t, err)
	require.Len(t, presence, 1)
	require.Equal(t, owned.TenantID, presence[0].TenantID)
	require.Len(t, presence[0].Employees, 1)
	require.Equal(t, employeeID, presence[0].Employees[0].ID)
	require.Len(t, presence[0].Customers, 1)
	require.Equal(t, customerID, presence[0].Customers[0].ID)

	profileID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO identity.users (id) VALUES ($1::uuid)`, profileID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE workspace_members SET user_id = $2::uuid WHERE id = $1`, owned.ERPUserID, profileID)
	require.NoError(t, err)
	accounts, err := rt.AccountsForPeople(ctx, []PersonRef{
		{ProfileID: profileID},
		{ProfileID: uuid.NewString(), VerifiedEmail: strings.ToUpper(staffEmail)},
	})
	require.NoError(t, err)
	require.Len(t, accounts[profileID], 1)
	require.Equal(t, "profile", accounts[profileID][0].LinkSource)
	require.Equal(t, owned.TenantID, accounts[profileID][0].TenantID)
	var byEmail []PersonAccount
	for id, list := range accounts {
		if id != profileID {
			byEmail = list
		}
	}
	require.Len(t, byEmail, 1)
	require.Equal(t, "email", byEmail[0].LinkSource)
	require.Equal(t, employeeID, byEmail[0].EmployeeID)
}

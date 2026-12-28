//go:build integration

package erp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// openEntityRuntime opens a runtime whose entity services are its own: the
// process-wide CRUD registry keeps the first registration, which in a test
// binary is an earlier test's runtime and its closed pool.
func openEntityRuntime(ctx context.Context, t *testing.T) (*Runtime, *pgxpool.Pool) {
	t.Helper()
	crud.SetDefaultRegistryForTest(nil)
	return openIntegrationRuntime(ctx, t)
}

// learnWorkspace is a provisioned workspace whose owner's account is linked
// to a LinearBits profile and has an employee record.
type learnWorkspace struct {
	tenantID, companyID, userID, employeeID, profileID, email string
}

func newLearnWorkspace(ctx context.Context, t *testing.T, rt *Runtime, pool *pgxpool.Pool) learnWorkspace {
	t.Helper()
	email := uniqueEmail("learner")
	res, err := provision(ctx, rt, email, "Learn Co "+uuid.NewString()[:6])
	require.NoError(t, err)
	ws := learnWorkspace{tenantID: res.TenantID, companyID: res.CompanyID, userID: res.ERPUserID, profileID: uuid.NewString(), email: email}
	_, err = pool.Exec(ctx, `INSERT INTO identity.users (id) VALUES ($1::uuid)`, ws.profileID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE workspace_members SET user_id = $2::uuid WHERE id = $1`, ws.userID, ws.profileID)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT e.id FROM employees e
		 WHERE e.tenant_id = $1::uuid AND e.company_id = $2 AND (e.user_id = $3 OR e.id = (SELECT employee_id FROM workspace_members WHERE id = $3))
		 LIMIT 1`, ws.tenantID, ws.companyID, ws.userID).Scan(&ws.employeeID), "the owner has an employee record")
	// Training is an optional app a new shop workspace starts without.
	_, err = pool.Exec(ctx, `UPDATE tenant_modules SET enabled = true WHERE tenant_id = $1::uuid AND module_code = 'training'`, ws.tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, subscription_type, raw_payload)
		SELECT $2, $1::uuid, NULL, m.id, m.code, true, 'active', 'included', '{}'
		  FROM modules m WHERE m.code = 'training'
		   AND NOT EXISTS (SELECT 1 FROM tenant_modules tm WHERE tm.tenant_id = $1::uuid AND tm.module_code = 'training')`,
		ws.tenantID, uuid.NewString())
	require.NoError(t, err)
	return ws
}

func (ws learnWorkspace) course(ctx context.Context, t *testing.T, pool *pgxpool.Pool, code string) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(ctx, `
		INSERT INTO training_courses (id, tenant_id, company_id, course_code, name, status, course_type)
		VALUES ($1, $2::uuid, $3, $4, $4, 'active', 'skills')`, id, ws.tenantID, ws.companyID, code)
	require.NoError(t, err)
	return id
}

func (ws learnWorkspace) assign(ctx context.Context, t *testing.T, pool *pgxpool.Pool, courseID string, enrolled time.Time) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(ctx, `
		INSERT INTO training_enrollments (id, tenant_id, company_id, employee_id, course_id, enrolled_at, status)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, 'assigned')`, id, ws.tenantID, ws.companyID, ws.employeeID, courseID, enrolled.Format(time.DateOnly))
	require.NoError(t, err)
	return id
}

type enrolmentState struct {
	status               string
	startedAt, completed *time.Time
}

func enrolment(ctx context.Context, t *testing.T, pool *pgxpool.Pool, id string) enrolmentState {
	t.Helper()
	var s enrolmentState
	require.NoError(t, pool.QueryRow(ctx, `SELECT status, started_at, completed_at FROM training_enrollments WHERE id = $1`, id).
		Scan(&s.status, &s.startedAt, &s.completed))
	return s
}

func TestSyncLearnCourseProgressMovesOnlyAssignedTraining(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	ws := newLearnWorkspace(ctx, t, rt, pool)

	learnID := "it-go-" + uuid.NewString()[:8]
	unassignedID := "it-py-" + uuid.NewString()[:8]
	courseID := ws.course(ctx, t, pool, LearnCourseCode(learnID))
	ws.course(ctx, t, pool, LearnCourseCode(unassignedID))
	enrolled := time.Now().UTC().AddDate(0, 0, -10)
	assigned := ws.assign(ctx, t, pool, courseID, enrolled)

	linked, err := rt.LearnLinkedProfileIDs(ctx)
	require.NoError(t, err)
	require.Contains(t, linked, ws.profileID)
	open, err := rt.OpenLearnAssignments(ctx, LearnAssignment{}, 1000)
	require.NoError(t, err)
	require.Contains(t, open, LearnAssignment{ProfileID: ws.profileID, CourseID: learnID})

	started := time.Now().UTC().AddDate(0, 0, -5)
	res, err := rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: ws.profileID, CourseID: learnID, StartedAt: &started})
	require.NoError(t, err)
	require.Equal(t, LearnSyncResult{Matched: 1, Started: 1}, res)
	state := enrolment(ctx, t, pool, assigned)
	require.Equal(t, "in_progress", state.status)
	require.Equal(t, started.Format(time.DateOnly), state.startedAt.Format(time.DateOnly))

	// Learn finished before the assignment: credited on the enrolment day.
	finished := enrolled.AddDate(0, 0, -30)
	res, err = rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: ws.profileID, CourseID: learnID, StartedAt: &started, CompletedAt: &finished})
	require.NoError(t, err)
	require.Equal(t, LearnSyncResult{Matched: 1, Completed: 1}, res)
	state = enrolment(ctx, t, pool, assigned)
	require.Equal(t, "completed", state.status)
	require.Equal(t, enrolled.Format(time.DateOnly), state.completed.Format(time.DateOnly))

	// Repeating changes nothing: the enrolment is no longer open.
	res, err = rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: ws.profileID, CourseID: learnID, StartedAt: &started, CompletedAt: &finished})
	require.NoError(t, err)
	require.Equal(t, LearnSyncResult{}, res)

	// A course the employer never assigned stays absent: no enrolment is made.
	res, err = rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: ws.profileID, CourseID: unassignedID, StartedAt: &started, CompletedAt: &started})
	require.NoError(t, err)
	require.Equal(t, LearnSyncResult{}, res)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM training_enrollments WHERE employee_id = $1`, ws.employeeID).Scan(&count))
	require.Equal(t, 1, count)

	// Another member's progress never reaches this employee.
	res, err = rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: uuid.NewString(), CourseID: learnID, StartedAt: &started})
	require.NoError(t, err)
	require.Zero(t, res.Matched)
}

func TestSyncLearnCourseProgressWaitsForAFutureEnrolment(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	ws := newLearnWorkspace(ctx, t, rt, pool)
	learnID := "it-later-" + uuid.NewString()[:8]
	courseID := ws.course(ctx, t, pool, LearnCourseCode(learnID))
	later := ws.assign(ctx, t, pool, courseID, time.Now().UTC().AddDate(0, 0, 14))

	now := time.Now().UTC()
	res, err := rt.SyncLearnCourseProgress(ctx, LearnCourseProgress{ProfileID: ws.profileID, CourseID: learnID, StartedAt: &now, CompletedAt: &now})
	require.NoError(t, err)
	require.Equal(t, LearnSyncResult{Matched: 1}, res)
	require.Equal(t, "assigned", enrolment(ctx, t, pool, later).status)
}

func TestImportLearnCoursesEnforcesTrainingCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openEntityRuntime(ctx, t)
	ws := newLearnWorkspace(ctx, t, rt, pool)
	learnID := "it-import-" + uuid.NewString()[:8]
	course := LearnCatalogCourse{ID: learnID, Title: "Graphs", Summary: "BFS and DFS", TopicCount: 2, ItemCount: 9, EstimatedHours: 3}

	req := ImportLearnCoursesRequest{ProfileID: ws.profileID, Email: ws.email, TenantID: ws.tenantID, CompanyID: ws.companyID, Courses: []LearnCatalogCourse{course}}
	res, err := rt.ImportLearnCourses(ctx, req)
	require.NoError(t, err)
	require.Len(t, res.Courses, 1)
	require.True(t, res.Courses[0].Created)
	var code, status, name string
	require.NoError(t, pool.QueryRow(ctx, `SELECT course_code, status, name FROM training_courses WHERE id = $1`, res.Courses[0].TrainingCourseID).Scan(&code, &status, &name))
	require.Equal(t, LearnCourseCode(learnID), code)
	require.Equal(t, "active", status)
	require.Equal(t, "Graphs", name)

	again, err := rt.ImportLearnCourses(ctx, req)
	require.NoError(t, err)
	require.False(t, again.Courses[0].Created)
	require.Equal(t, res.Courses[0].TrainingCourseID, again.Courses[0].TrainingCourseID)

	// A member of the workspace whose role cannot create courses is refused.
	cashier := uniqueEmail("cashier")
	cashierID := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, full_name, status, linearbits_member, created_at, updated_at)
		VALUES ($1, $2::uuid, $3, 'Cashier', 'active', true, now(), now())`, cashierID, ws.tenantID, cashier)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_default, is_active, status, assigned_date, created_at, updated_at)
		VALUES ($1, $2, $3::uuid, $4, 'pos_cashier', true, true, 'active', now(), now(), now())`, uuid.NewString(), cashierID, ws.tenantID, ws.companyID)
	require.NoError(t, err)
	_, err = rt.ImportLearnCourses(ctx, ImportLearnCoursesRequest{Email: cashier, TenantID: ws.tenantID, CompanyID: ws.companyID, Courses: []LearnCatalogCourse{course}})
	var ce *ClientError
	require.True(t, errors.As(err, &ce), "want a client error, got %v", err)
	require.Equal(t, 403, ce.Status)

	// Someone outside the workspace is refused.
	_, err = rt.ImportLearnCourses(ctx, ImportLearnCoursesRequest{Email: uniqueEmail("stranger"), TenantID: ws.tenantID, CompanyID: ws.companyID, Courses: []LearnCatalogCourse{course}})
	require.True(t, errors.As(err, &ce), "want a client error, got %v", err)
	require.Equal(t, 403, ce.Status)
}

func TestImportLearnCoursesOpensOnlyFromTheWorkspaceNetworks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openEntityRuntime(ctx, t)
	ws := newLearnWorkspace(ctx, t, rt, pool)
	require.NoError(t, rt.app.ModuleServices().Deps.TenantSecurity.Upsert(ctx, erpsecurity.Settings{
		TenantID: ws.tenantID, AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: true,
	}))
	learnID := "it-net-" + uuid.NewString()[:8]
	req := ImportLearnCoursesRequest{ProfileID: ws.profileID, Email: ws.email, TenantID: ws.tenantID, CompanyID: ws.companyID,
		Courses: []LearnCatalogCourse{{ID: learnID, Title: "Networks", TopicCount: 1, ItemCount: 2, EstimatedHours: 1}}}
	imported := func() int {
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM training_courses WHERE tenant_id = $1::uuid AND course_code = $2`,
			ws.tenantID, LearnCourseCode(learnID)).Scan(&n))
		return n
	}

	for name, outside := range map[string]context.Context{
		"another network": erpcontract.WithClientIP(ctx, "198.51.100.4"),
		"no address":      ctx,
	} {
		_, err := rt.ImportLearnCourses(outside, req)
		var refused *ClientError
		require.ErrorAs(t, err, &refused, name)
		require.Equal(t, 403, refused.Status, name)
		require.Contains(t, refused.Message, "only from the networks", name)
		require.Zero(t, imported(), name)
	}

	res, err := rt.ImportLearnCourses(erpcontract.WithClientIP(ctx, "203.0.113.20"), req)
	require.NoError(t, err)
	require.Len(t, res.Courses, 1)
	require.True(t, res.Courses[0].Created)
	require.Equal(t, 1, imported())
}

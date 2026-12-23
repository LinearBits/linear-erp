package erp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// LearnCourseCodePrefix marks a training course imported from Linear Learn:
// its course_code is LEARN:<Learn course id>.
const LearnCourseCodePrefix = erpcontract.LearnCourseCodePrefix

const trainingPluginID = "training"

// LearnCourseCode is the training course code of a Linear Learn course.
func LearnCourseCode(learnCourseID string) string {
	return erpcontract.LearnCourseCode(learnCourseID)
}

type (
	LearnCourseProgress       = erpcontract.LearnCourseProgress
	LearnSyncResult           = erpcontract.LearnSyncResult
	LearnAssignment           = erpcontract.LearnAssignment
	LearnCatalogCourse        = erpcontract.LearnCatalogCourse
	ImportLearnCoursesRequest = erpcontract.ImportLearnCoursesRequest
	ImportedLearnCourse       = erpcontract.ImportedLearnCourse
	ImportLearnCoursesResult  = erpcontract.ImportLearnCoursesResult
)

type learnEnrollmentRef struct {
	id, tenantID, companyID string
}

func (r *Runtime) trainingService() (*trainingservice.Service, error) {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil || r.app.DBPool() == nil {
		return nil, errRuntimeNotInitialized
	}
	r.trainingOnce.Do(func() { r.training = trainingservice.New(r.app.ModuleServices().Deps) })
	return r.training, nil
}

var errRuntimeNotInitialized = errors.New("erp runtime is not initialized")

// SyncLearnCourseProgress records a member's Linear Learn progress on the
// training their employers assigned them: in every workspace, each open
// enrolment of a LEARN:<course> training course held by an employee linked
// to the member (users.pad_profile_id, through users.employee_id or
// employees.user_id) is started, or completed, through the training module's
// own lifecycle. It never creates an enrolment: an employer sees only the
// learning it assigned. A workspace with training off is skipped. Repeating a
// sync changes nothing.
func (r *Runtime) SyncLearnCourseProgress(ctx context.Context, progress LearnCourseProgress) (LearnSyncResult, error) {
	var out LearnSyncResult
	profileID := strings.TrimSpace(progress.ProfileID)
	courseID := strings.TrimSpace(progress.CourseID)
	if _, err := uuid.Parse(profileID); err != nil || courseID == "" {
		return out, nil
	}
	if progress.StartedAt == nil && progress.CompletedAt == nil {
		return out, nil
	}
	svc, err := r.trainingService()
	if err != nil {
		return out, err
	}
	refs, err := r.openLearnEnrollments(ctx, profileID, courseID)
	if err != nil {
		return out, err
	}
	enabled := map[string]bool{}
	var errs []error
	for _, ref := range refs {
		on, known := enabled[ref.tenantID]
		if !known {
			on = r.pluginOn(ctx, ref.tenantID, trainingPluginID)
			enabled[ref.tenantID] = on
		}
		if !on {
			continue
		}
		out.Matched++
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: ref.tenantID, CompanyID: ref.companyID})
		outcome, err := svc.ApplyExternalProgress(scoped, ref.id, trainingservice.ExternalProgress{
			StartedAt: progress.StartedAt, CompletedAt: progress.CompletedAt,
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("training enrolment %s: %w", ref.id, err))
			continue
		}
		switch outcome {
		case trainingservice.ExternalProgressStarted:
			out.Started++
		case trainingservice.ExternalProgressCompleted:
			out.Completed++
		}
	}
	return out, errors.Join(errs...)
}

// openLearnEnrollments are the open (assigned or in-progress) enrolments of
// the Learn course held by employees linked to the member and still with
// the company.
func (r *Runtime) openLearnEnrollments(ctx context.Context, profileID, courseID string) ([]learnEnrollmentRef, error) {
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT DISTINCT e.id, e.tenant_id::text, e.company_id
		  FROM training_enrollments e
		  JOIN training_courses c
		    ON c.id = e.course_id AND c.tenant_id = e.tenant_id AND c.company_id = e.company_id
		  JOIN employees emp
		    ON emp.id = e.employee_id AND emp.tenant_id = e.tenant_id
		  JOIN users u
		    ON u.tenant_id = e.tenant_id AND (u.employee_id = emp.id OR emp.user_id = u.id)
		 WHERE u.pad_profile_id = $1::uuid
		   AND u.deleted_at IS NULL
		   AND COALESCE(u.status, 'active') = 'active'
		   AND emp.deleted_at IS NULL
		   AND emp.employment_status NOT IN ('terminated', 'resigned')
		   AND lower(c.course_code) = lower($2)
		   AND e.status IN ('assigned', 'in_progress')
		   AND COALESCE(e.archived, false) = false
		   AND COALESCE(e.voided, false) = false
		 ORDER BY e.id`, profileID, LearnCourseCode(courseID))
	if err != nil {
		return nil, fmt.Errorf("erp list learn enrolments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (learnEnrollmentRef, error) {
		var ref learnEnrollmentRef
		err := row.Scan(&ref.id, &ref.tenantID, &ref.companyID)
		return ref, err
	})
}

// OpenLearnAssignments pages through the members and Learn courses of open
// LEARN:<course> training enrolments held by linked employees, ordered by
// member then course, after the given one (zero value: from the start).
func (r *Runtime) OpenLearnAssignments(ctx context.Context, after LearnAssignment, limit int) ([]LearnAssignment, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []LearnAssignment{}, nil
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	afterProfile := strings.TrimSpace(after.ProfileID)
	if afterProfile == "" {
		afterProfile = uuid.Nil.String()
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT DISTINCT u.pad_profile_id::text, substr(c.course_code, length($1) + 1)
		  FROM training_enrollments e
		  JOIN training_courses c
		    ON c.id = e.course_id AND c.tenant_id = e.tenant_id AND c.company_id = e.company_id
		  JOIN employees emp
		    ON emp.id = e.employee_id AND emp.tenant_id = e.tenant_id
		  JOIN users u
		    ON u.tenant_id = e.tenant_id AND (u.employee_id = emp.id OR emp.user_id = u.id)
		 WHERE u.pad_profile_id IS NOT NULL
		   AND u.deleted_at IS NULL
		   AND COALESCE(u.status, 'active') = 'active'
		   AND emp.deleted_at IS NULL
		   AND emp.employment_status NOT IN ('terminated', 'resigned')
		   AND upper(left(c.course_code, length($1))) = $1
		   AND length(c.course_code) > length($1)
		   AND e.status IN ('assigned', 'in_progress')
		   AND COALESCE(e.archived, false) = false
		   AND COALESCE(e.voided, false) = false
		   AND (u.pad_profile_id, substr(c.course_code, length($1) + 1)) > ($2::uuid, $3::text)
		 ORDER BY 1, 2
		 LIMIT $4`, LearnCourseCodePrefix, afterProfile, after.CourseID, limit)
	if err != nil {
		return nil, fmt.Errorf("erp list open learn assignments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LearnAssignment, error) {
		var a LearnAssignment
		err := row.Scan(&a.ProfileID, &a.CourseID)
		return a, err
	})
}

const (
	learnLinkedProfilesPageSize = 1000
	learnLinkedProfilesMaxRows  = 50_000
)

// LearnLinkedProfileIDs are the members with an open LEARN:<course> training
// enrolment through a linked employee: the only members whose Learn progress
// a sync can record. Uses a UNION of the two indexed join paths and keyset
// pagination capped at learnLinkedProfilesMaxRows.
func (r *Runtime) LearnLinkedProfileIDs(ctx context.Context) ([]string, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []string{}, nil
	}
	bypassCtx := tenant.BypassContext(ctx)
	out := make([]string, 0)
	after := ""
	for len(out) < learnLinkedProfilesMaxRows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pageLimit := min(learnLinkedProfilesPageSize, learnLinkedProfilesMaxRows-len(out))
		rows, err := r.app.DBPool().Query(bypassCtx, learnLinkedProfileIDsQuery, LearnCourseCodePrefix, after, pageLimit)
		if err != nil {
			return nil, fmt.Errorf("erp list learn-linked members: %w", err)
		}
		page, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, fmt.Errorf("erp list learn-linked members: %w", err)
		}
		out = append(out, page...)
		if len(page) < pageLimit {
			break
		}
		after = page[len(page)-1]
	}
	return out, nil
}

const learnLinkedProfileIDsQuery = `
	SELECT pad_profile_id
	  FROM (
	    SELECT u.pad_profile_id::text AS pad_profile_id
	      FROM training_enrollments e
	      JOIN training_courses c
	        ON c.id = e.course_id AND c.tenant_id = e.tenant_id AND c.company_id = e.company_id
	      JOIN employees emp
	        ON emp.id = e.employee_id AND emp.tenant_id = e.tenant_id
	      JOIN users u
	        ON u.tenant_id = e.tenant_id AND u.employee_id = emp.id
	     WHERE u.pad_profile_id IS NOT NULL
	       AND u.deleted_at IS NULL
	       AND emp.deleted_at IS NULL
	       AND upper(left(c.course_code, length($1))) = $1
	       AND e.status IN ('assigned', 'in_progress')
	       AND COALESCE(e.archived, false) = false
	       AND COALESCE(e.voided, false) = false
	       AND ($2::text = '' OR u.pad_profile_id::text > $2::text)
	    UNION
	    SELECT u.pad_profile_id::text AS pad_profile_id
	      FROM training_enrollments e
	      JOIN training_courses c
	        ON c.id = e.course_id AND c.tenant_id = e.tenant_id AND c.company_id = e.company_id
	      JOIN employees emp
	        ON emp.id = e.employee_id AND emp.tenant_id = e.tenant_id
	      JOIN users u
	        ON u.tenant_id = e.tenant_id AND u.id = emp.user_id
	     WHERE u.pad_profile_id IS NOT NULL
	       AND u.deleted_at IS NULL
	       AND emp.deleted_at IS NULL
	       AND upper(left(c.course_code, length($1))) = $1
	       AND e.status IN ('assigned', 'in_progress')
	       AND COALESCE(e.archived, false) = false
	       AND COALESCE(e.voided, false) = false
	       AND ($2::text = '' OR u.pad_profile_id::text > $2::text)
	  ) linked
	 ORDER BY 1
	 LIMIT $3`

func (r *Runtime) pluginOn(ctx context.Context, tenantID, pluginID string) bool {
	services := r.app.ModuleServices()
	if services == nil || services.Deps.PluginEnabled == nil {
		return true
	}
	on, err := services.Deps.PluginEnabled(tenant.BypassContext(ctx), tenantID, pluginID)
	return err == nil && on
}

// ImportLearnCourses adds Linear Learn courses to a company's training
// catalog as active LEARN:<id> courses, acting as the member's own account in
// that workspace: they must be able to open the company and hold
// training_courses:create there. A course the company already has (by code,
// archived ones included) is returned as it is. Each course is created
// through the training module's entity service, so its validation runs.
func (r *Runtime) ImportLearnCourses(ctx context.Context, req ImportLearnCoursesRequest) (*ImportLearnCoursesResult, error) {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil || r.app.ModuleServices().CRUDRegistry == nil {
		return nil, errRuntimeNotInitialized
	}
	email := normalizeEmail(req.Email)
	tenantID, companyID := strings.TrimSpace(req.TenantID), strings.TrimSpace(req.CompanyID)
	if email == "" || tenantID == "" || companyID == "" {
		return nil, &ClientError{Status: 400, Message: "Choose the workspace and company to import into."}
	}
	if len(req.Courses) == 0 {
		return &ImportLearnCoursesResult{Courses: []ImportedLearnCourse{}}, nil
	}
	cl, err := r.resolveTenantSessionClaims(ctx, req.ProfileID, email, tenantID, companyID, erpcontract.SignInFrom(ctx).At)
	if err != nil {
		return nil, bridgeClientError(err)
	}
	if err := r.CheckSignIn(ctx, cl.TenantID, cl.UserID); err != nil {
		return nil, err
	}
	if !r.pluginOn(ctx, cl.TenantID, trainingPluginID) {
		return nil, &ClientError{Status: 403, Message: "Training is turned off in this workspace."}
	}
	scoped := memberScope(ctx, cl)
	if err := platformauth.CheckPermission(scoped, "training_courses", platformauth.ActionCreate); err != nil {
		return nil, bridgeClientError(err)
	}
	courses := r.app.ModuleServices().CRUDRegistry.Get(trainingtypes.EntityTrainingCourse)
	if courses == nil {
		return nil, &ClientError{Status: 503, Message: "Training is not available on this server."}
	}
	out := &ImportLearnCoursesResult{Courses: make([]ImportedLearnCourse, 0, len(req.Courses))}
	seen := map[string]bool{}
	for _, course := range req.Courses {
		learnID := strings.TrimSpace(course.ID)
		code := LearnCourseCode(learnID)
		if learnID == "" || seen[strings.ToLower(code)] {
			continue
		}
		seen[strings.ToLower(code)] = true
		existing, err := r.app.ModuleServices().Deps.CRUD.ListData(scoped, trainingtypes.EntityTrainingCourse, map[string]any{
			"tenant_id": cl.TenantID, "company_id": cl.CompanyID, "course_code": code,
			"include_archived": true, "__fields": []string{"id", "name", "course_code"},
		}, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(existing) > 0 {
			out.Courses = append(out.Courses, ImportedLearnCourse{
				LearnCourseID: learnID, TrainingCourseID: fmt.Sprint(existing[0]["id"]),
				CourseCode: fmt.Sprint(existing[0]["course_code"]), Name: fmt.Sprint(existing[0]["name"]),
			})
			continue
		}
		created, err := courses.Create(scoped, learnTrainingCoursePayload(course, code))
		if err != nil {
			return nil, bridgeClientError(err)
		}
		out.Courses = append(out.Courses, ImportedLearnCourse{
			LearnCourseID: learnID, TrainingCourseID: fmt.Sprint(created["id"]),
			CourseCode: code, Name: fmt.Sprint(created["name"]), Created: true,
		})
	}
	return out, nil
}

func learnTrainingCoursePayload(course LearnCatalogCourse, code string) map[string]any {
	details := []string{}
	if s := strings.TrimSpace(course.Summary); s != "" {
		details = append(details, s)
	}
	details = append(details, fmt.Sprintf("Synced from Linear Learn (%s, %s).",
		countLabel(course.TopicCount, "topic"), countLabel(course.ItemCount, "learning item")))
	hours := course.EstimatedHours
	if hours < 1 {
		hours = 1
	}
	title := strings.TrimSpace(course.Title)
	if title == "" {
		title = code
	}
	return map[string]any{
		"course_code":    code,
		"name":           title,
		"course_type":    "skills",
		"duration_hours": hours,
		"description":    strings.Join(details, "\n\n"),
		"status":         "active",
	}
}

func countLabel(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// memberScope is the request scope of a member's own ERP session.
func memberScope(ctx context.Context, cl *claims.Claims) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{
		TenantID:     cl.TenantID,
		CompanyID:    cl.CompanyID,
		UserID:       cl.UserID,
		Role:         cl.Role,
		BaseRoleType: cl.BaseRoleType,
		RoleID:       cl.RoleID,
		Held:         tenant.Held(cl.WarehouseIDs, cl.OtherRoles),
		EmployeeID:   cl.EmployeeID,
	})
}

// bridgeClientError turns an ERP refusal into a ClientError with its status
// and message; any other error passes through.
func bridgeClientError(err error) error {
	if err == nil {
		return nil
	}
	var ce *ClientError
	if errors.As(err, &ce) {
		return err
	}
	if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
		return &ClientError{Status: st, Message: apperr.ClientMessage(err)}
	}
	return err
}

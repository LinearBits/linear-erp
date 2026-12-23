package service

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// LearnEnrollmentRef identifies an open Learn-synced training enrollment.
type LearnEnrollmentRef struct {
	ID        string
	TenantID  string
	CompanyID string
}

// LearnAssignmentRef identifies a (profileID, courseID) pair with an open
// Learn-synced training enrollment.
type LearnAssignmentRef struct {
	ProfileID string
	CourseID  string
}

// ListOpenLearnEnrollments returns open (assigned or in-progress) enrollments
// for courseCode held by employees linked to profileID. The caller controls
// bypass scope via ctx.
func ListOpenLearnEnrollments(ctx context.Context, pool db.Pool, profileID, courseCode string) ([]LearnEnrollmentRef, error) {
	rows, err := pool.Query(ctx, `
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
		 ORDER BY e.id`, profileID, courseCode)
	if err != nil {
		return nil, fmt.Errorf("erp list learn enrolments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LearnEnrollmentRef, error) {
		var ref LearnEnrollmentRef
		err := row.Scan(&ref.ID, &ref.TenantID, &ref.CompanyID)
		return ref, err
	})
}

// ListOpenLearnAssignments pages through open Learn-synced assignments after
// (afterProfile, afterCourseID). The caller controls bypass scope via ctx.
func ListOpenLearnAssignments(ctx context.Context, pool db.Pool, codePrefix, afterProfile, afterCourseID string, limit int) ([]LearnAssignmentRef, error) {
	rows, err := pool.Query(ctx, `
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
		 LIMIT $4`, codePrefix, afterProfile, afterCourseID, limit)
	if err != nil {
		return nil, fmt.Errorf("erp list open learn assignments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LearnAssignmentRef, error) {
		var a LearnAssignmentRef
		err := row.Scan(&a.ProfileID, &a.CourseID)
		return a, err
	})
}

// LearnLinkedProfileIDsQuery pages through distinct members with an open
// Learn-synced training enrollment via either employee link direction.
const LearnLinkedProfileIDsQuery = `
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

// ListLearnLinkedProfileIDs returns the members with an open Learn-synced
// training enrollment through a linked employee, paged with keyset pagination
// up to maxRows. The caller controls bypass scope via ctx.
func ListLearnLinkedProfileIDs(ctx context.Context, pool db.Pool, codePrefix string, pageSize, maxRows int) ([]string, error) {
	if pool == nil {
		return []string{}, nil
	}
	out := make([]string, 0)
	after := ""
	for len(out) < maxRows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pageLimit := min(pageSize, maxRows-len(out))
		rows, err := pool.Query(ctx, LearnLinkedProfileIDsQuery, codePrefix, after, pageLimit)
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

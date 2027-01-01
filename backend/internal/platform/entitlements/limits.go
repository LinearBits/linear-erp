package entitlements

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PlanLimits is how much of a workspace its platform plan covers; nil is no
// limit. A limit only refuses the next one: a workspace over it, because the
// plan changed, keeps and uses everything it has.
type PlanLimits struct {
	People    *int `json:"people"`
	Companies *int `json:"companies"`
	Tills     *int `json:"tills"`
}

// TillCounter counts a workspace's tills in use by company. The point of sale
// answers it; without one a workspace has no tills.
type TillCounter interface {
	TillsByCompany(ctx context.Context, tenantID, exceptID string) (map[string]int, error)
}

// Use is how much of one thing a workspace has, and what its plan covers.
type Use struct {
	Used int `json:"used"`
	// Limit is nil without a limit.
	Limit *int `json:"limit"`
}

// WorkspaceUse is what a workspace uses of its plan.
type WorkspaceUse struct {
	// Plan is the plan's name, "" for a workspace on no plan.
	Plan      string `json:"plan"`
	People    Use    `json:"people"`
	Companies Use    `json:"companies"`
	Tills     *Use   `json:"tills,omitempty"`
}

// limitsOf reads the name and limits of the workspace's plan. A plan taken off
// sale still limits the workspaces on it.
func limitsOf(ctx context.Context, q db.DBTX, tenantID string) (string, PlanLimits, error) {
	var name string
	var l PlanLimits
	err := q.QueryRow(ctx, `
		SELECT p.name, p.people_limit, p.company_limit, p.till_limit
		  FROM tenants t
		  JOIN platform_plans p ON p.code = lower(btrim(t.subscription_plan))
		 WHERE t.id = $1 AND t.deleted_at IS NULL`, tenantID).Scan(&name, &l.People, &l.Companies, &l.Tills)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", PlanLimits{}, nil
	}
	if err != nil {
		return "", PlanLimits{}, fmt.Errorf("load plan limits: %w", err)
	}
	return name, l, nil
}

// UseOf counts what the workspace uses. tills may be nil.
func UseOf(ctx context.Context, q db.DBTX, tenantID string, tills TillCounter) (WorkspaceUse, error) {
	scope := tenant.FromContext(ctx)
	var (
		plan   string
		limits PlanLimits
		err    error
	)
	if !tenant.IsSystemTenant(tenantID) && !scope.IsSuperAdmin() && !scope.PlatformOwner {
		plan, limits, err = limitsOf(ctx, q, tenantID)
		if err != nil {
			return WorkspaceUse{}, err
		}
	}
	out := WorkspaceUse{Plan: plan, People: Use{Limit: limits.People}, Companies: Use{Limit: limits.Companies}}
	open, err := openCompanies(ctx, q, tenantID)
	if err != nil {
		return WorkspaceUse{}, err
	}
	out.Companies.Used = len(open)
	if out.People.Used, err = countPeople(ctx, q, tenantID, "", ""); err != nil {
		return WorkspaceUse{}, err
	}
	if tills != nil {
		byCompany, err := tills.TillsByCompany(ctx, tenantID, "")
		if err != nil {
			return WorkspaceUse{}, err
		}
		out.Tills = &Use{Used: tillsIn(byCompany, open, ""), Limit: limits.Tills}
	}
	return out, nil
}

// AdmitPeople runs give, which gives somebody access to the workspace, and
// refuses it when more people then have access than the plan covers. Call it in
// the transaction that keeps what give wrote: the refusal undoes it. A second
// role, or a change to somebody who has access already, takes no place.
func AdmitPeople(ctx context.Context, tenantID string, give func() error) error {
	checked := false
	err := withLimits(ctx, tenantID, func(q db.DBTX, limits PlanLimits) error {
		if limits.People == nil {
			return nil
		}
		checked = true
		before, err := countPeople(ctx, q, tenantID, "", "")
		if err != nil {
			return err
		}
		if err := give(); err != nil {
			return err
		}
		after, err := countPeople(ctx, q, tenantID, "", "")
		if err != nil || after <= before || after <= *limits.People {
			return err
		}
		return peopleReached(before, *limits.People)
	})
	if err != nil || checked {
		return err
	}
	return give()
}

// RoomForPerson refuses inviting email when the plan covers nobody else. An
// invitation takes no place until it is accepted, which is checked again.
// Call it in a transaction.
func RoomForPerson(ctx context.Context, tenantID, email string) error {
	return withLimits(ctx, tenantID, func(q db.DBTX, limits PlanLimits) error {
		if limits.People == nil {
			return nil
		}
		used, err := countPeople(ctx, q, tenantID, "", "")
		if err != nil || used < *limits.People {
			return err
		}
		others, err := countPeople(ctx, q, tenantID, email, "")
		if err != nil || others < used {
			return err
		}
		return peopleReached(used, *limits.People)
	})
}

func peopleReached(used, limit int) error {
	return limitReached("people", used, limit, fmt.Sprintf(
		"the workspace's plan covers %s, and every place is taken; remove somebody's access or move to a bigger plan",
		counted(limit, "person", "people")))
}

type unlimited struct{}

// Unlimited marks ctx as giving access that somebody has already, such as the
// role a sign-in writes down: no limit is checked under it.
func Unlimited(ctx context.Context) context.Context {
	return context.WithValue(ctx, unlimited{}, true)
}

// AdmitCompany refuses opening companyID, a new company or one that was
// archived or switched off, when the plan covers no more, or when the people or
// tills that come back with it are more than the plan covers. Call it in the
// transaction that opens the company, before or after the write, and only when
// the company was not open. tills may be nil.
func AdmitCompany(ctx context.Context, tenantID, companyID string, tills TillCounter) error {
	return withLimits(ctx, tenantID, func(q db.DBTX, limits PlanLimits) error {
		open, err := openCompanies(ctx, q, tenantID)
		if err != nil {
			return err
		}
		delete(open, companyID)
		if limits.Companies != nil && len(open) >= *limits.Companies {
			return limitReached("companies", len(open), *limits.Companies,
				fmt.Sprintf("the workspace's plan covers %s, and that many are open; archive one or move to a bigger plan", counted(*limits.Companies, "company", "companies")))
		}
		if limits.People != nil {
			without, err := countPeople(ctx, q, tenantID, "", companyID)
			if err != nil {
				return err
			}
			with, err := countPeopleOpening(ctx, q, tenantID, companyID)
			if err != nil {
				return err
			}
			if with > without && with > *limits.People {
				return limitReached("people", without, *limits.People,
					fmt.Sprintf("with this company %s would have access, and the workspace's plan covers %d", counted(with, "person", "people"), *limits.People))
			}
		}
		if limits.Tills == nil || tills == nil {
			return nil
		}
		byCompany, err := tills.TillsByCompany(ctx, tenantID, "")
		if err != nil {
			return err
		}
		without, with := tillsIn(byCompany, open, ""), tillsIn(byCompany, open, companyID)
		if with > without && with > *limits.Tills {
			return limitReached("tills", without, *limits.Tills,
				fmt.Sprintf("with this company the workspace would have %s, and its plan covers %d", counted(with, "till", "tills"), *limits.Tills))
		}
		return nil
	})
}

// AdmitTill refuses putting registerID in use in companyID when others take
// every till the plan covers. Call it in the transaction that does, before or
// after the write, and only when the register was not in use.
func AdmitTill(ctx context.Context, tenantID, companyID, registerID string, tills TillCounter) error {
	return withLimits(ctx, tenantID, func(q db.DBTX, limits PlanLimits) error {
		if limits.Tills == nil {
			return nil
		}
		open, err := openCompanies(ctx, q, tenantID)
		if err != nil {
			return err
		}
		others, err := tills.TillsByCompany(ctx, tenantID, registerID)
		if err != nil {
			return err
		}
		used := tillsIn(others, open, companyID)
		if used < *limits.Tills {
			return nil
		}
		return limitReached("tills", used, *limits.Tills,
			fmt.Sprintf("the workspace's plan covers %s, and that many are in use; retire one or move to a bigger plan", counted(*limits.Tills, "till", "tills")))
	})
}

// TillFree reports whether the plan covers another till in companyID, for a
// till that is only made when there is room.
func TillFree(ctx context.Context, tenantID, companyID string, tills TillCounter) (bool, error) {
	err := AdmitTill(ctx, tenantID, companyID, "", tills)
	if IsLimit(err) {
		return false, nil
	}
	return err == nil, err
}

// IsLimit reports whether err is a plan's limit refusing something.
func IsLimit(err error) bool {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return false
	}
	details, ok := app.Details.(map[string]any)
	return ok && details["plan_limit"] != nil
}

func limitReached(kind string, used, limit int, message string) error {
	return apperr.Conflict(message).WithDetails(map[string]any{"plan_limit": kind, "used": used, "limit": limit})
}

// withLimits runs check on ctx's transaction when the workspace's plan limits
// anything. The workspace's row is written first, so two who take the last
// place go one after the other: a transaction at repeatable read that waited
// for the other fails on the write and is run again. There is nothing to hold
// outside a transaction, and nothing is checked.
func withLimits(ctx context.Context, tenantID string, check func(q db.DBTX, limits PlanLimits) error) error {
	tx := db.TxFromContext(ctx)
	scope := tenant.FromContext(ctx)
	if free, _ := ctx.Value(unlimited{}).(bool); free || tx == nil || strings.TrimSpace(tenantID) == "" ||
		tenant.IsSystemTenant(tenantID) || scope.IsSuperAdmin() || scope.PlatformOwner || scope.ImpersonatorID != "" {
		return nil
	}
	_, limits, err := limitsOf(ctx, tx, tenantID)
	if err != nil || limits == (PlanLimits{}) {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE tenants SET updated_at = updated_at WHERE id = $1`, tenantID)
	if err != nil {
		return fmt.Errorf("hold the workspace for its plan's limits: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("hold the workspace for its plan's limits: workspace not found")
	}
	return check(tx, limits)
}

const openCompanySQL = `c.deleted_at IS NULL AND c.is_active AND NOT c.archived`

func openCompanies(ctx context.Context, q db.DBTX, tenantID string) (map[string]bool, error) {
	rows, err := q.Query(ctx, `SELECT c.id FROM companies c WHERE c.tenant_id = $1::uuid AND `+openCompanySQL, tenantID)
	if err != nil {
		return nil, fmt.Errorf("count companies: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("count companies: %w", err)
	}
	open := make(map[string]bool, len(ids))
	for _, id := range ids {
		open[id] = true
	}
	return open, nil
}

// peopleSQL counts the accounts that can sign in to the workspace and hold a
// role in an open company or in all of them, till-only accounts included and a
// role that starts later too. Customers of the portal and the platform's own
// operators are nobody's staff. $2 is the email of an account to leave out, $3 a
// company to take as closed and $4 one to take as open.
const peopleSQL = `
SELECT count(DISTINCT ur.member_id)
  FROM user_roles ur
  JOIN workspace_members u ON u.id = ur.member_id
  LEFT JOIN companies c ON c.id = ur.company_id
 WHERE ur.tenant_id = $1::uuid AND ur.deleted_at IS NULL AND u.deleted_at IS NULL
   AND ($2 = '' OR lower(u.email) <> lower($2))
   AND COALESCE(ur.is_active, true) AND lower(COALESCE(NULLIF(btrim(ur.status), ''), 'active')) = 'active'
   AND (ur.expires_at IS NULL OR ur.expires_at > now())
   AND lower(COALESCE(NULLIF(btrim(ur.base_role_type), ''), btrim(ur.role_type), '')) NOT IN ('customer', 'platform_admin')
   AND (COALESCE(ur.company_id, '') = '' OR c.id = $4 OR (c.id <> $3 AND `

func countPeople(ctx context.Context, q db.DBTX, tenantID, exceptEmail, closed string) (int, error) {
	return peopleCount(ctx, q, tenantID, exceptEmail, closed, "")
}

func countPeopleOpening(ctx context.Context, q db.DBTX, tenantID, companyID string) (int, error) {
	return peopleCount(ctx, q, tenantID, "", "", companyID)
}

func peopleCount(ctx context.Context, q db.DBTX, tenantID, exceptEmail, closed, open string) (int, error) {
	var n int
	err := q.QueryRow(ctx, peopleSQL+openCompanySQL+`)) AND `+identity.UsableAccountSQL("u"),
		tenantID, exceptEmail, closed, open).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count people with access: %w", err)
	}
	return n, nil
}

// tillsIn adds up the tills of the open companies, and of also when set.
func tillsIn(byCompany map[string]int, open map[string]bool, also string) int {
	n := 0
	for company, tills := range byCompany {
		if open[company] || (also != "" && company == also) {
			n += tills
		}
	}
	return n
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

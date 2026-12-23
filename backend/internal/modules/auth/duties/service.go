package duties

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service keeps the pairs, tells who holds them and records the reviews.
type Service struct {
	pool db.Pool
	tx   db.TxManager
	crud plugincaps.CRUDPort
}

func New(pool db.Pool, tx db.TxManager, crud plugincaps.CRUDPort) *Service {
	return &Service{pool: pool, tx: tx, crud: crud}
}

// PairsResponse lists the company's pairs, those switched off included.
type PairsResponse struct {
	Pairs []Pair `json:"pairs"`
	// CanChange: the caller administers the company.
	CanChange bool `json:"can_change"`
}

// SavePairRequest switches a pair on or off, or adds one of the company's own.
type SavePairRequest struct {
	First  string `json:"first"`
	Second string `json:"second"`
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
}

type RemovePairRequest struct {
	First  string `json:"first"`
	Second string `json:"second"`
}

// RoleToCheck is a role somebody is about to be given.
type RoleToCheck struct {
	RoleType string `json:"role_type"`
	RoleID   string `json:"role_id"`
}

// PreviewRequest asks which pairs would end up in one pair of hands: a person's
// roles with more, a set of roles, or a role as it is being written.
type PreviewRequest struct {
	// UserID adds the roles this person has in the company.
	UserID string `json:"user_id"`
	// ExceptAssignmentIDs leaves out assignments about to be changed.
	ExceptAssignmentIDs []string      `json:"except_assignment_ids"`
	Roles               []RoleToCheck `json:"roles"`
	// BaseRoleType and Permissions describe a role not saved yet.
	BaseRoleType string `json:"base_role_type"`
	Permissions  []struct {
		Resource string `json:"resource"`
		Action   string `json:"action"`
		Granted  bool   `json:"granted"`
	} `json:"permissions"`
	// Restrictions are what that role never allows; "*" is every area.
	Restrictions []struct {
		Resource string `json:"resource"`
		Action   string `json:"action"`
	} `json:"restrictions"`
}

// never reports whether the role being written refuses permission whatever else
// it allows.
func (r PreviewRequest) never(permission string) bool {
	resource, action, _ := strings.Cut(permission, ":")
	for _, rule := range r.Restrictions {
		area := platformauth.NormalizeResource(rule.Resource)
		if (area == resource || area == "*") && (rule.Action == "*" || string(platformauth.NormalizeAction(rule.Action)) == action) {
			return true
		}
	}
	return false
}

type PreviewResponse struct {
	// Pairs are the ones the roles hold together that the person does not hold
	// already.
	Pairs []Pair `json:"pairs"`
	// Already are the ones the person holds with the roles they have.
	Already []Pair `json:"already"`
	// Everything: an administrator's role, which holds every permission.
	Everything bool `json:"everything"`
}

// RegisterFunctions registers the pairs and the access review.
func RegisterFunctions(registry *functions.Registry, s *Service) {
	manage := functions.WithPermission("accesscontrol", platformauth.ActionManage)
	functions.RegisterTyped(registry, "listPermissionPairs", s.List, functions.WithPermission("accesscontrol", platformauth.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "savePermissionPair", s.Save, manage, functions.WithWholeCompany())
	functions.RegisterTyped(registry, "removePermissionPair", s.Remove, manage, functions.WithWholeCompany())
	// Whoever may give roles or write them asks before doing it; Preview checks.
	functions.RegisterTyped(registry, "previewPermissionPairs", s.Preview, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getAccessReview", s.Review, manage, functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getSignedAccessReview", s.Signed, manage, functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "signOffAccessReview", s.SignOff, manage, functions.WithWholeCompany())
}

func companyScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" || scope.UserID == "" {
		return scope, apperr.BadRequest("open a company first")
	}
	return scope, nil
}

func administers(scope tenant.Scope) bool { return scope.HasRole(approvalchain.IsAdminRole) }

// stored reads what the company said about pairs.
func stored(ctx context.Context, q db.DBTX, scope tenant.Scope) ([]Pair, error) {
	rows, err := q.Query(ctx, `SELECT first_permission, second_permission, mode, reason FROM permission_pairs
		WHERE tenant_id = $1::uuid AND company_id = $2 ORDER BY created_at, id`, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	var out []Pair
	var p Pair
	_, err = pgx.ForEachRow(rows, []any{&p.First, &p.Second, &p.Mode, &p.Reason}, func() error {
		out = append(out, p)
		return nil
	})
	return out, err
}

func (s *Service) pairs(ctx context.Context, q db.DBTX, scope tenant.Scope) ([]Pair, error) {
	own, err := stored(ctx, q, scope)
	return withStored(own), err
}

func (s *Service) List(ctx context.Context, _ struct{}) (*PairsResponse, error) {
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	pairs, err := s.pairs(ctx, postgres.Querier(ctx, s.pool), scope)
	if err != nil {
		return nil, err
	}
	return &PairsResponse{Pairs: pairs, CanChange: administers(scope)}, nil
}

// change runs fn and its audit entry in one transaction, holding the company's
// lock on its pairs. Only an administrator decides what one person may not
// hold: whoever gives roles would otherwise switch off what warns about them.
func (s *Service) change(ctx context.Context, fn func(ctx context.Context, q db.DBTX, scope tenant.Scope) (*audit.Entry, error)) error {
	scope, err := companyScope(ctx)
	if err != nil {
		return err
	}
	if !administers(scope) {
		return apperr.Forbidden("only an administrator of the company can change this")
	}
	return db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		q := postgres.Querier(ctx, s.pool)
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('permission_pairs:' || $1::text, 0))`, scope.CompanyID); err != nil {
			return err
		}
		entry, err := fn(ctx, q, scope)
		if err != nil || entry == nil {
			return err
		}
		return audit.Insert(ctx, q, *entry)
	})
}

func pairEntry(ctx context.Context, action string, before, after *Pair) *audit.Entry {
	values := func(p *Pair) map[string]any {
		if p == nil {
			return map[string]any{}
		}
		return map[string]any{"mode": p.Mode, "reason": p.Reason}
	}
	changes := audit.Diff(values(before), values(after))
	if len(changes) == 0 {
		return nil
	}
	named := after
	if named == nil {
		named = before
	}
	entry := audit.NewEntry(ctx, "PermissionPair", named.key(), action)
	entry.EntityName, entry.Changes = named.First+" with "+named.Second, changes
	return &entry
}

func (s *Service) Save(ctx context.Context, req SavePairRequest) (*Pair, error) {
	next, err := newPair(req.First, req.Second)
	if err != nil {
		return nil, err
	}
	next.Mode, next.Reason = strings.TrimSpace(req.Mode), strings.TrimSpace(req.Reason)
	if next.Mode == "" {
		next.Mode = ModeWarn
	}
	if next.Mode != ModeWarn && next.Mode != ModeOff {
		return nil, apperr.Validation("a pair either warns or is switched off")
	}
	if len([]rune(next.Reason)) > maxReason {
		return nil, apperr.Validation("keep the reason under 200 characters")
	}
	err = s.change(ctx, func(ctx context.Context, q db.DBTX, scope tenant.Scope) (*audit.Entry, error) {
		all, err := s.pairs(ctx, q, scope)
		if err != nil {
			return nil, err
		}
		var before *Pair
		if i := slices.IndexFunc(all, func(p Pair) bool { return p.key() == next.key() }); i >= 0 {
			before = &all[i]
			if before.Starting {
				next.Starting, next.Reason = true, before.Reason
			}
		} else if len(all) >= maxOwnPairs {
			return nil, apperr.Conflict("the list is full. Remove a pair first")
		}
		reason := next.Reason
		if next.Starting {
			reason = "" // the code words it
		}
		if _, err := q.Exec(ctx, `INSERT INTO permission_pairs (tenant_id, company_id, first_permission, second_permission, mode, reason, updated_by_id)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (tenant_id, company_id, first_permission, second_permission)
			DO UPDATE SET mode = EXCLUDED.mode, reason = EXCLUDED.reason, updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
			scope.TenantID, scope.CompanyID, next.First, next.Second, next.Mode, reason, scope.UserID); err != nil {
			return nil, err
		}
		action := "update"
		if before == nil {
			action = "create"
		}
		return pairEntry(ctx, action, before, &next), nil
	})
	if err != nil {
		return nil, err
	}
	return &next, nil
}

// Remove takes a pair of the company's own off the list. Removing one that is
// not there changes nothing.
func (s *Service) Remove(ctx context.Context, req RemovePairRequest) (*PairsResponse, error) {
	gone, err := newPair(req.First, req.Second)
	if err != nil {
		return nil, err
	}
	var left []Pair
	err = s.change(ctx, func(ctx context.Context, q db.DBTX, scope tenant.Scope) (*audit.Entry, error) {
		all, err := s.pairs(ctx, q, scope)
		if err != nil {
			return nil, err
		}
		left = all
		i := slices.IndexFunc(all, func(p Pair) bool { return p.key() == gone.key() })
		if i < 0 {
			return nil, nil
		}
		if all[i].Starting {
			return nil, apperr.Conflict("every company starts with this pair. Switch it off instead")
		}
		before := all[i]
		left = slices.Delete(slices.Clone(all), i, i+1)
		if _, err := q.Exec(ctx, `DELETE FROM permission_pairs WHERE tenant_id = $1::uuid AND company_id = $2 AND first_permission = $3 AND second_permission = $4`,
			scope.TenantID, scope.CompanyID, before.First, before.Second); err != nil {
			return nil, err
		}
		return pairEntry(ctx, "delete", &before, nil), nil
	})
	if err != nil {
		return nil, err
	}
	return &PairsResponse{Pairs: left, CanChange: true}, nil
}

// mayPreview reports whether the caller may give roles or write them. Somebody's
// own roles are answered only to whoever manages access.
func mayPreview(ctx context.Context, person bool) bool {
	ctx = plugincaps.WithSilentPermissionCheck(ctx)
	if platformauth.HasPermissionCtx(ctx, "accesscontrol", platformauth.ActionManage) {
		return true
	}
	return !person && (platformauth.HasPermissionCtx(ctx, "role", platformauth.ActionCreate) ||
		platformauth.HasPermissionCtx(ctx, "role", platformauth.ActionEdit) ||
		platformauth.HasPermissionCtx(ctx, "invitation", platformauth.ActionCreate) ||
		platformauth.HasPermissionCtx(ctx, "user", platformauth.ActionCreate))
}

func (s *Service) Preview(ctx context.Context, req PreviewRequest) (*PreviewResponse, error) {
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	userID := strings.TrimSpace(req.UserID)
	if !mayPreview(ctx, userID != "") {
		return nil, apperr.Forbidden("your role cannot give or write roles")
	}
	q := postgres.Querier(ctx, s.pool)
	pairs, err := s.pairs(ctx, q, scope)
	if err != nil {
		return nil, err
	}
	out := &PreviewResponse{Pairs: []Pair{}, Already: []Pair{}}
	if len(req.Permissions) > 0 || strings.TrimSpace(req.BaseRoleType) != "" {
		out.Pairs = slices.DeleteFunc(heldBy(pairs, draftRole(ctx, req)), func(p Pair) bool { return req.never(p.First) || req.never(p.Second) })
		return out, nil
	}
	var held []tenant.RoleGrant
	if userID != "" {
		rows, err := authrepo.CompanyAccess(ctx, q, scope.TenantID, scope.CompanyID, userID)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if !slices.Contains(req.ExceptAssignmentIDs, r.AssignmentID) {
				held = append(held, r.Grant)
			}
		}
	}
	given, err := s.rolesToCheck(ctx, q, scope, req.Roles)
	if err != nil {
		return nil, err
	}
	if everything(given) || everything(held) {
		out.Everything = true
		return out, nil
	}
	out.Already = heldBy(pairs, allowedBy(ctx, held))
	for _, p := range heldBy(pairs, allowedBy(ctx, append(slices.Clone(held), given...))) {
		if !slices.ContainsFunc(out.Already, func(a Pair) bool { return a.key() == p.key() }) {
			out.Pairs = append(out.Pairs, p)
		}
	}
	return out, nil
}

// draftRole is what the role being written would allow: its own word on an
// action, else the built-in role's under it.
func draftRole(ctx context.Context, req PreviewRequest) Allowed {
	allowed := Allowed(platformauth.ListEffectivePermissions(ctx, strings.ToLower(strings.TrimSpace(req.BaseRoleType)), "", ""))
	for _, p := range req.Permissions {
		resource, action := platformauth.NormalizeResource(p.Resource), string(platformauth.NormalizeAction(p.Action))
		if resource == "" || action == "" {
			continue
		}
		row := allowed[resource]
		if row == nil {
			row = map[string]bool{}
			for a, granted := range allowed["*"] {
				row[a] = granted
			}
			allowed[resource] = row
		}
		row[action] = p.Granted
	}
	return allowed
}

// rolesToCheck reads the roles asked about; a role of another company or
// workspace is not found.
func (s *Service) rolesToCheck(ctx context.Context, q db.DBTX, scope tenant.Scope, roles []RoleToCheck) ([]tenant.RoleGrant, error) {
	var out []tenant.RoleGrant
	for _, r := range roles {
		grant := tenant.RoleGrant{Role: strings.ToLower(strings.TrimSpace(r.RoleType)), RoleID: strings.TrimSpace(r.RoleID)}
		if grant.RoleID != "" {
			err := q.QueryRow(ctx, `SELECT lower(COALESCE(NULLIF(btrim(base_role_type), ''), btrim(role_code), '')) FROM roles
				WHERE id = $1 AND deleted_at IS NULL AND (tenant_id = $2::uuid OR (tenant_id IS NULL AND is_system_role))
				  AND (company_id IS NULL OR company_id = '' OR company_id = $3)`, grant.RoleID, scope.TenantID, scope.CompanyID).Scan(&grant.BaseRoleType)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.NotFound("role", grant.RoleID)
			}
			if err != nil {
				return nil, err
			}
			grant.Role = grant.BaseRoleType
		}
		if grant.Role != "" {
			out = append(out, grant)
		}
	}
	return out, nil
}

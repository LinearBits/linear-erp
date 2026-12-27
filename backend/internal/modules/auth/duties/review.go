package duties

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxNote       = 500
	reviewsListed = 24
)

// PersonAccess is one person as an access review shows them. What is
// stored of a signed review has no name or email: those are read again.
type PersonAccess struct {
	UserID string `json:"user_id"`
	Name   string `json:"name,omitempty"`
	Email  string `json:"email,omitempty"`
	// CanSignIn is false for an account that is suspended or switched off.
	CanSignIn bool `json:"can_sign_in"`
	// LastSignIn is empty for somebody who never signed in.
	LastSignIn string     `json:"last_sign_in,omitempty"`
	Roles      []RoleHeld `json:"roles"`
	// Administrator holds every permission, and with it every pair.
	Administrator bool   `json:"administrator"`
	Pairs         []Pair `json:"pairs"`
}

type RoleHeld struct {
	RoleType string `json:"role_type"`
	// RoleName is a custom role's name.
	RoleName string `json:"role_name,omitempty"`
	RoleID   string `json:"role_id,omitempty"`
	// EveryCompany marks a role that covers every company of the workspace.
	EveryCompany bool `json:"every_company"`
	// Branches are the ones the role covers; none is every branch.
	Branches []string `json:"branches"`
	EndsAt   string   `json:"ends_at,omitempty"`
}

// ReviewResponse is who has access to the company now.
type ReviewResponse struct {
	People []PersonAccess `json:"people"`
	// Fingerprint names exactly this list: signing off another one is refused.
	Fingerprint string         `json:"fingerprint"`
	At          string         `json:"at"`
	Signed      []SignedReview `json:"signed"`
	CanSignOff  bool           `json:"can_sign_off"`
}

// SignedReview is a review somebody signed off.
type SignedReview struct {
	ID            string `json:"id"`
	SignedOffBy   string `json:"signed_off_by"`
	SignedOffName string `json:"signed_off_name"`
	At            string `json:"at"`
	Note          string `json:"note"`
	PeopleCount   int    `json:"people_count"`
	ConflictCount int    `json:"conflict_count"`
	// People is filled in for one review, not in a list.
	People []PersonAccess `json:"people,omitempty"`
}

type SignedReviewRequest struct {
	ID string `json:"id"`
}

type SignOffRequest struct {
	Fingerprint string `json:"fingerprint"`
	Note        string `json:"note"`
}

// people is everybody with a role in the company, each with the pairs their
// roles hold together.
func (s *Service) people(ctx context.Context, q db.DBTX, scope tenant.Scope) ([]PersonAccess, error) {
	rows, err := authrepo.CompanyAccess(ctx, q, scope.TenantID, scope.CompanyID, "")
	if err != nil {
		return nil, err
	}
	pairs, err := s.pairs(ctx, q, scope)
	if err != nil {
		return nil, err
	}
	branches, err := s.branchNames(ctx, scope, rows)
	if err != nil {
		return nil, err
	}
	out := []PersonAccess{}
	grants := map[string][]tenant.RoleGrant{}
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].UserID != r.UserID {
			person := PersonAccess{UserID: r.UserID, Name: r.FullName, Email: r.Email, CanSignIn: identity.AccountUsable(r.Active, r.Status), Pairs: []Pair{}}
			if r.LastSignIn != nil {
				person.LastSignIn = r.LastSignIn.UTC().Format(time.RFC3339)
			}
			out = append(out, person)
		}
		role := RoleHeld{RoleType: r.Grant.Role, RoleName: r.RoleName, RoleID: r.Grant.RoleID, EveryCompany: r.Grant.CompanyID == "", Branches: []string{}}
		for _, id := range r.Grant.WarehouseIDs {
			role.Branches = append(role.Branches, branches[id])
		}
		slices.Sort(role.Branches)
		if r.EndsAt != nil {
			role.EndsAt = r.EndsAt.UTC().Format(time.RFC3339)
		}
		out[len(out)-1].Roles = append(out[len(out)-1].Roles, role)
		grants[r.UserID] = append(grants[r.UserID], r.Grant)
	}
	// People with the same roles hold the same pairs.
	known := map[string][]Pair{}
	for i := range out {
		held := grants[out[i].UserID]
		if everything(held) {
			out[i].Administrator = true
			continue
		}
		key := tenant.GrantsKey(held)
		found, seen := known[key]
		if !seen {
			found = heldBy(pairs, allowedBy(ctx, held))
			known[key] = found
		}
		out[i].Pairs = found
	}
	return out, nil
}

func (s *Service) branchNames(ctx context.Context, scope tenant.Scope, rows []authrepo.CompanyAccessRow) (map[string]string, error) {
	names := map[string]string{}
	for _, r := range rows {
		for _, id := range r.Grant.WarehouseIDs {
			names[id] = "A branch that was removed"
		}
	}
	if len(names) == 0 {
		return names, nil
	}
	ids := make([]string, 0, len(names))
	for id := range names {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for chunk := range slices.Chunk(ids, 500) {
		found, err := s.crud.ListData(ctx, "Warehouse", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "id": map[string]any{"$in": chunk}, "__fields": []string{"id", "name"}, "__skip_total": true,
		}, int32(len(chunk)), 0)
		if err != nil {
			return nil, err
		}
		for _, row := range found {
			names[conv.AsString(row["id"])] = strings.TrimSpace(conv.AsString(row["name"]))
		}
	}
	return names, nil
}

// fingerprint names who has which roles and which pairs. A sign-in since then
// does not change it; a role given or ended, a suspension or a pair does.
func fingerprint(people []PersonAccess) string {
	bare := slices.Clone(people)
	for i := range bare {
		bare[i].LastSignIn, bare[i].Name, bare[i].Email = "", "", ""
	}
	slices.SortFunc(bare, func(a, b PersonAccess) int { return strings.Compare(a.UserID, b.UserID) })
	raw, _ := json.Marshal(bare)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}

func conflicts(people []PersonAccess) int {
	n := 0
	for _, p := range people {
		if len(p.Pairs) > 0 {
			n++
		}
	}
	return n
}

// hideFields empties what the caller's role may not read of an account.
func hideFields(ctx context.Context, people []PersonAccess) {
	visible := access.ReadableDirectoryFields(ctx, "User", "full_name", "email", "last_login_at")
	for i := range people {
		if !slices.Contains(visible, "full_name") {
			people[i].Name = ""
		}
		if !slices.Contains(visible, "email") {
			people[i].Email = ""
		}
		if !slices.Contains(visible, "last_login_at") {
			people[i].LastSignIn = ""
		}
	}
}

func (s *Service) Review(ctx context.Context, _ struct{}) (*ReviewResponse, error) {
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	q := postgres.Querier(ctx, s.pool)
	people, err := s.people(ctx, q, scope)
	if err != nil {
		return nil, err
	}
	out := &ReviewResponse{Fingerprint: fingerprint(people), At: time.Now().UTC().Format(time.RFC3339), CanSignOff: administers(scope)}
	if out.Signed, err = s.signed(ctx, q, scope, ""); err != nil {
		return nil, err
	}
	hideFields(ctx, people)
	out.People = people
	return out, nil
}

// signed lists the reviews signed off, the latest first, or the one id names
// with what it looked at.
func (s *Service) signed(ctx context.Context, q db.DBTX, scope tenant.Scope, id string) ([]SignedReview, error) {
	rows, err := q.Query(ctx, `SELECT r.id, r.signed_off_by, COALESCE(NULLIF(btrim(u.full_name), ''), ''), r.created_at, r.note, r.people_count, r.conflict_count,
			CASE WHEN $3 <> '' THEN r.people END
		FROM access_reviews r LEFT JOIN workspace_members u ON u.tenant_id = r.tenant_id AND u.id::text = r.signed_off_by
		WHERE r.tenant_id = $1::uuid AND r.company_id = $2 AND ($3 = '' OR r.id = $3)
		ORDER BY r.created_at DESC, r.id LIMIT $4`, scope.TenantID, scope.CompanyID, id, reviewsListed)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SignedReview, error) {
		var r SignedReview
		var at time.Time
		var people []byte
		if err := row.Scan(&r.ID, &r.SignedOffBy, &r.SignedOffName, &at, &r.Note, &r.PeopleCount, &r.ConflictCount, &people); err != nil {
			return r, err
		}
		r.At = at.UTC().Format(time.RFC3339)
		if people != nil {
			return r, json.Unmarshal(people, &r.People)
		}
		return r, nil
	})
}

func (s *Service) Signed(ctx context.Context, req SignedReviewRequest) (*SignedReview, error) {
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.BadRequest("choose a review")
	}
	q := postgres.Querier(ctx, s.pool)
	found, err := s.signed(ctx, q, scope, id)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, apperr.NotFound("access review", id)
	}
	review := found[0]
	ids := make([]string, len(review.People))
	for i, p := range review.People {
		ids[i] = p.UserID
	}
	rows, err := q.Query(ctx, `SELECT id, COALESCE(btrim(full_name), ''), COALESCE(btrim(email), '') FROM workspace_members
		WHERE tenant_id = $1::uuid AND id::text = ANY($2) AND deleted_at IS NULL`, scope.TenantID, ids)
	if err != nil {
		return nil, err
	}
	type named struct{ name, email string }
	names := map[string]named{}
	var userID string
	var n named
	if _, err := pgx.ForEachRow(rows, []any{&userID, &n.name, &n.email}, func() error {
		names[userID] = n
		return nil
	}); err != nil {
		return nil, err
	}
	for i := range review.People {
		who := names[review.People[i].UserID]
		review.People[i].Name, review.People[i].Email = who.name, who.email
	}
	hideFields(ctx, review.People)
	return &review, nil
}

// SignOff records that an administrator looked at who has access, with the list
// they looked at. A list that changed since they opened it is refused.
func (s *Service) SignOff(ctx context.Context, req SignOffRequest) (*SignedReview, error) {
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	if !administers(scope) {
		return nil, apperr.Forbidden("only an administrator of the company can sign off who has access")
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > maxNote {
		return nil, apperr.Validation("keep the note under 500 characters")
	}
	var out SignedReview
	err = db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		q := postgres.Querier(ctx, s.pool)
		// A second click must not sign the same list off twice.
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('access_reviews:' || $1::text, 0))`, scope.CompanyID); err != nil {
			return err
		}
		people, err := s.people(ctx, q, scope)
		if err != nil {
			return err
		}
		if fingerprint(people) != strings.TrimSpace(req.Fingerprint) {
			return apperr.Conflict("who has access changed since you opened this list. Look at it again, then sign it off")
		}
		id, err := s.justSigned(ctx, q, scope, fingerprint(people))
		if err != nil {
			return err
		}
		if id == "" {
			if id, err = s.record(ctx, q, scope, people, note); err != nil {
				return err
			}
		}
		found, err := s.signed(ctx, q, scope, id)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return apperr.Internal("read the review", errors.New("not stored"))
		}
		out = found[0]
		out.People = nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// justSigned is the review the caller signed off a moment ago with the same
// list: a repeated click answers with it.
func (s *Service) justSigned(ctx context.Context, q db.DBTX, scope tenant.Scope, print string) (string, error) {
	var id string
	var people []PersonAccess
	err := q.QueryRow(ctx, `SELECT id, people FROM access_reviews
		WHERE tenant_id = $1::uuid AND company_id = $2 AND signed_off_by = $3 AND created_at > now() - interval '1 minute'
		ORDER BY created_at DESC LIMIT 1`, scope.TenantID, scope.CompanyID, scope.UserID).Scan(&id, &people)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && fingerprint(people) != print) {
		return "", nil
	}
	return id, err
}

func (s *Service) record(ctx context.Context, q db.DBTX, scope tenant.Scope, people []PersonAccess, note string) (string, error) {
	kept := slices.Clone(people)
	for i := range kept {
		kept[i].Name, kept[i].Email = "", ""
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	if _, err := q.Exec(ctx, `INSERT INTO access_reviews (id, tenant_id, company_id, signed_off_by, note, people_count, conflict_count, people)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb)`,
		id, scope.TenantID, scope.CompanyID, scope.UserID, note, len(people), conflicts(people), string(raw)); err != nil {
		return "", err
	}
	entry := audit.NewEntry(ctx, "AccessReview", id, "create")
	entry.EntityName = "Who has access"
	entry.Changes = audit.Diff(map[string]any{}, map[string]any{"people": len(people), "people_with_conflicts": conflicts(people)})
	if err := audit.Insert(ctx, q, entry); err != nil {
		return "", err
	}
	return id, crud.PublishCreated(ctx, "AccessReview", id, map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "signed_off_by": scope.UserID,
		"note": note, "people_count": len(people), "conflict_count": conflicts(people),
	})
}

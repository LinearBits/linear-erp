// Package service holds the memberships plugin service layer.
package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/memberships/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	entityMember = "Member"
	entityTier   = "MembershipTier"
)

// InvoiceCreator saves a finance Invoice through its entity service, so an
// issued invoice is journaled and starts the membership it bills in the same
// transaction.
type InvoiceCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

// Service provides memberships domain validation and orchestration helpers.
type Service struct {
	deps    pluginkit.ServiceDeps
	periods *repository.Periods
}

// New constructs the memberships service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps, periods: repository.NewPeriods(deps.DB)}
}

func (s *Service) invoiceCreator() (InvoiceCreator, error) {
	svc := crud.Get("Invoice")
	if svc == nil {
		return nil, apperr.ServiceUnavailable("Turn the Finance app on to bill memberships.")
	}
	return svc, nil
}

func (s *Service) location(ctx context.Context) *time.Location {
	return companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
}

func (s *Service) today(ctx context.Context) time.Time {
	return companyday.Date(s.deps.Now(ctx), s.location(ctx))
}

// endDay is the last day of the membership, or nil when it has none.
func (s *Service) endDay(ctx context.Context, member map[string]any) *time.Time {
	at := conv.ToTime(member["expires_at"])
	if at.IsZero() {
		return nil
	}
	day := companyday.OfDocument(at, s.location(ctx))
	return &day
}

// daysExpired is how many days ago the membership ended: 0 while it runs, and for
// one without an end.
func (s *Service) daysExpired(ctx context.Context, member map[string]any) int {
	end := s.endDay(ctx, member)
	if end == nil {
		return 0
	}
	return max(int(s.today(ctx).Sub(*end).Hours()/24), 0)
}

func (s *Service) lockMember(ctx context.Context, id string) (map[string]any, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entityMember, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, apperr.NotFound(entityMember, id)
	}
	return rows[0], nil
}

// tier returns a membership tier members can be put on.
func (s *Service) tier(ctx context.Context, id string) (map[string]any, error) {
	if id == "" {
		return nil, apperr.Validation("choose a membership tier")
	}
	tier, err := s.deps.CRUD.Get(ctx, entityTier, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if tier == nil {
		return nil, apperr.Validation("that membership tier no longer exists; choose another")
	}
	if !tierOpen(tier) {
		return nil, apperr.Validation(text(tier["name"]) + " is not an active membership tier; choose another")
	}
	return tier, nil
}

func tierOpen(tier map[string]any) bool {
	status := strings.ToLower(text(tier["status"]))
	return !gone(tier) && (status == "" || status == "active")
}

func gone(row map[string]any) bool { return conv.ToBool(row["archived"]) || conv.ToBool(row["voided"]) }

func text(v any) string { return strings.TrimSpace(conv.AsString(v)) }

func dayText(day time.Time) string { return day.Format("2 Jan 2006") }

// saveMember writes patch to a locked member with its audit entry, in the
// caller's transaction, and tells the rest of the workspace when its status
// moved.
func (s *Service) saveMember(ctx context.Context, before, patch map[string]any, action string, about map[string]any) (map[string]any, error) {
	id := text(before["id"])
	after, err := s.deps.CRUD.Update(ctx, entityMember, id, patch)
	if err != nil {
		return nil, err
	}
	changed := map[string]any{}
	was := map[string]any{}
	for field, value := range patch {
		changed[field], was[field] = value, before[field]
	}
	if err := s.audit(ctx, after, action, audit.Diff(was, changed), about); err != nil {
		return nil, err
	}
	if err := crud.PublishStatusChange(ctx, entityMember, id, before, after); err != nil {
		return nil, err
	}
	return after, nil
}

// audit records a change to a member in the caller's transaction, so a change
// nobody can account for is not made.
func (s *Service) audit(ctx context.Context, member map[string]any, action string, changes []audit.ChangeSet, about map[string]any) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	return audit.Insert(ctx, tx, audit.Entry{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, UserID: scope.UserID,
		EntityType: entityMember, EntityID: text(member["id"]), EntityName: text(member["member_number"]),
		Action: action, Changes: changes, Metadata: about, Timestamp: s.deps.Now(ctx),
		ImpersonatorID: scope.ImpersonatorID, ImpersonatorRole: scope.ImpersonatorRole,
	})
}

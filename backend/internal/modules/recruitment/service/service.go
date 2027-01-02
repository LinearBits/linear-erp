package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service owns recruitment write rules and the hire action.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the recruitment service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

func (s *Service) crudPort() plugincaps.CRUDPort {
	return s.deps.CRUD
}

// JobPostingConfig wires generic JobPosting writes.
func (s *Service) JobPostingConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = NormalizeJobPostingCreate
		cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
			if err := NormalizeJobPostingUpdate(ctx, data); err != nil {
				return err
			}
			_, err := entityplugin.LockRow(ctx, s.crudPort(), types.EntityJobPosting, id)
			return err
		}
		cfg.BeforeCreate = func(_ context.Context, data map[string]any) error {
			return checkJobPostingRanges(data)
		}
		cfg.BeforeUpdate = func(_ context.Context, _ string, merged map[string]any) error {
			return checkJobPostingRanges(merged)
		}
	}
}

// JobApplicationConfig wires generic JobApplication writes: the posting must
// belong to the caller's company and be open (active) to take a new
// application or move one forward, and a hired application (the record of an
// Employee's hire) cannot be deleted.
func (s *Service) JobApplicationConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = NormalizeJobApplicationCreate
		cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
			if err := NormalizeJobApplicationUpdate(ctx, data); err != nil {
				return err
			}
			_, err := entityplugin.LockRow(ctx, s.crudPort(), types.EntityJobApplication, id)
			return err
		}
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			posting, err := s.openPostingForUpdate(ctx, data)
			if err != nil {
				return err
			}
			if err := s.checkApplicationDate(ctx, posting, data); err != nil {
				return err
			}
			return s.refuseDuplicateApplication(ctx, "", data)
		}
		cfg.BeforeUpdate = func(ctx context.Context, id string, merged map[string]any) error {
			stored, err := s.crudPort().Get(ctx, types.EntityJobApplication, id)
			if err != nil {
				return err
			}
			identityChanged := entityplugin.Trimmed(stored, "job_posting_id") != entityplugin.Trimmed(merged, "job_posting_id") ||
				!strings.EqualFold(entityplugin.Trimmed(stored, "candidate_email"), entityplugin.Trimmed(merged, "candidate_email"))
			if entityplugin.StatusOf(stored) == types.ApplicationHired &&
				(identityChanged || entityplugin.Trimmed(stored, "candidate_name") != entityplugin.Trimmed(merged, "candidate_name")) {
				return apperr.Conflict("the candidate and posting cannot change after hiring")
			}
			// A new application date, or a dated application moved to another
			// posting, meets the rules of a new application.
			postingMoved := entityplugin.Trimmed(stored, "job_posting_id") != entityplugin.Trimmed(merged, "job_posting_id")
			if dateOnlyKey(stored["applied_date"]) != dateOnlyKey(merged["applied_date"]) ||
				(postingMoved && !entityplugin.IsBlank(merged["applied_date"])) {
				posting, err := s.posting(ctx, merged)
				if err != nil {
					return err
				}
				if err := s.checkApplicationDate(ctx, posting, merged); err != nil {
					return err
				}
			}
			reopened := entityplugin.StatusOf(stored) == types.ApplicationRejected && entityplugin.StatusOf(merged) != types.ApplicationRejected
			if (identityChanged || reopened) && entityplugin.StatusOf(merged) != types.ApplicationRejected {
				if _, err := s.openPostingForUpdate(ctx, merged); err != nil {
					return err
				}
				return s.refuseDuplicateApplication(ctx, id, merged)
			}
			if applicationAdvances(stored, merged) {
				_, err := s.openPostingForUpdate(ctx, merged)
				return err
			}
			return s.requirePosting(ctx, merged)
		}
		cfg.BeforeDelete = s.guardApplicationDelete
	}
}

// applicationAdvances reports whether an update moves the application to
// another posting or forward in the pipeline (rejecting it is not forward).
func applicationAdvances(stored, merged map[string]any) bool {
	if strings.TrimSpace(conv.AsString(stored["job_posting_id"])) != strings.TrimSpace(conv.AsString(merged["job_posting_id"])) {
		return true
	}
	from := strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	to := strings.ToLower(strings.TrimSpace(conv.AsString(merged["status"])))
	return to != from && to != types.ApplicationRejected
}

func (s *Service) requirePosting(ctx context.Context, data map[string]any) error {
	_, err := s.posting(ctx, data)
	return err
}

// requireOpenPosting refuses an application whose posting is a draft, closed
// (inactive) or archived: it takes no applicants.
func (s *Service) openPostingForUpdate(ctx context.Context, data map[string]any) (map[string]any, error) {
	postingID := entityplugin.Trimmed(data, "job_posting_id")
	if postingID == "" {
		return nil, apperr.Validation("job_posting_id is required")
	}
	posting, err := entityplugin.LockRow(ctx, s.crudPort(), types.EntityJobPosting, postingID)
	if apperr.IsNotFound(err) {
		return nil, apperr.Validation("job posting not found")
	}
	if err != nil {
		return nil, err
	}
	return posting, postingOpen(posting)
}

func (s *Service) checkApplicationDate(ctx context.Context, posting, application map[string]any) error {
	today := companyday.Today(ctx, s.crudPort(), tenant.FromContext(ctx).CompanyID, s.deps.Now(ctx))
	applied := today
	if !entityplugin.IsBlank(application["applied_date"]) {
		var err error
		applied, err = entityplugin.ParseDateOnly(application["applied_date"], "applied_date")
		if err != nil {
			return err
		}
	}
	if applied.After(today) {
		return apperr.Validation("applied_date cannot be in the future")
	}
	for _, key := range []string{"posted_date", "closing_date"} {
		if entityplugin.IsBlank(posting[key]) {
			continue
		}
		date, err := entityplugin.ParseDateOnly(posting[key], key)
		if err != nil {
			return err
		}
		if key == "posted_date" && applied.Before(date) {
			return apperr.Validation("the application date is before the posting opens")
		}
		if key == "closing_date" && applied.After(date) {
			return apperr.Validation("the application date is after the posting closes")
		}
	}
	application["applied_date"] = applied.Format(time.DateOnly)
	return nil
}

// dateOnlyKey is a stored or sent date as YYYY-MM-DD, "" when blank; text
// that is not a date compares as itself.
func dateOnlyKey(v any) string {
	if entityplugin.IsBlank(v) {
		return ""
	}
	if d, err := entityplugin.ParseDateOnly(v, "date"); err == nil {
		return d.Format(time.DateOnly)
	}
	return strings.TrimSpace(conv.AsString(v))
}

func (s *Service) refuseDuplicateApplication(ctx context.Context, currentID string, data map[string]any) error {
	email := entityplugin.Trimmed(data, "candidate_email")
	if email == "" {
		return nil
	}
	filters := map[string]any{
		"job_posting_id":   entityplugin.Trimmed(data, "job_posting_id"),
		"candidate_email":  map[string]any{"$ieq": email},
		"status":           map[string]any{"$ne": types.ApplicationRejected},
		"include_archived": true,
		"__skip_total":     true,
	}
	if currentID != "" {
		filters["id"] = map[string]any{"$ne": currentID}
	}
	rows, _, err := s.crudPort().List(ctx, types.EntityJobApplication, filters, 1, 0)
	if err == nil && len(rows) > 0 {
		return apperr.Conflict("the candidate already has an application for this posting")
	}
	return err
}

func postingOpen(posting map[string]any) error {
	name := strings.TrimSpace(conv.AsString(posting["name"]))
	if conv.ToBool(posting["archived"]) {
		return apperr.Validation("job posting " + name + " is archived and takes no applications")
	}
	switch status := strings.ToLower(strings.TrimSpace(conv.AsString(posting["status"]))); status {
	case "active":
		return nil
	case "draft":
		return apperr.Validation("job posting " + name + " is still a draft; open it before taking applications")
	default:
		return apperr.Validation("job posting " + name + " is closed and takes no applications")
	}
}

func (s *Service) posting(ctx context.Context, data map[string]any) (map[string]any, error) {
	postingID := strings.TrimSpace(conv.AsString(data["job_posting_id"]))
	if postingID == "" {
		return nil, apperr.Validation("job_posting_id is required")
	}
	posting, err := s.crudPort().Get(ctx, types.EntityJobPosting, postingID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, apperr.Validation("job posting not found")
		}
		return nil, err
	}
	if posting == nil {
		return nil, apperr.Validation("job posting not found")
	}
	return posting, nil
}

func (s *Service) guardApplicationDelete(ctx context.Context, id string) error {
	stored, err := s.crudPort().Get(ctx, types.EntityJobApplication, id)
	if err != nil {
		return err
	}
	if strings.EqualFold(conv.AsString(stored["status"]), types.ApplicationHired) {
		return apperr.Conflict("a hired application is the record of an employee's hire and cannot be deleted")
	}
	return nil
}

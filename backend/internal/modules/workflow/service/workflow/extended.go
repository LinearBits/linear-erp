package workflowsvc

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxResourceNameLen = 120

// errNothingToUpdate rejects an update that names no field to change.
var errNothingToUpdate = apperr.Validation("nothing to update: send at least one field to change")

// requireWorkflowValues takes field name and value pairs and reports the first
// blank value as a validation error.
func requireWorkflowValues(fieldsAndValues ...string) error {
	for i := 0; i+1 < len(fieldsAndValues); i += 2 {
		if strings.TrimSpace(fieldsAndValues[i+1]) == "" {
			return apperr.Validation(fieldsAndValues[i] + " is required")
		}
	}
	return nil
}

// validateResourceName bounds a resource name; blank is left to the caller
// (required on create, "keep" on update).
func validateResourceName(name string) error {
	if utf8.RuneCountInString(name) > maxResourceNameLen {
		return apperr.Validation(fmt.Sprintf("name must not exceed %d characters", maxResourceNameLen))
	}
	return nil
}

func (s *Service) ListSecrets(ctx context.Context) ([]Secret, error) {
	return s.repo().ListSecrets(ctx)
}

// secretNameTaken turns the store's refusal of a second secret with the same
// name into a conflict the client can act on. Workflows refer to a secret by
// its name, so the name is unique per company exactly as written.
func secretNameTaken(err error, name string) error {
	if dbErr := apperr.NormalizeDBError(err); dbErr != nil && dbErr.ErrorCode == apperr.ErrCodeAlreadyExists {
		return apperr.Conflict(fmt.Sprintf("a secret named %q already exists", name))
	}
	return err
}

// CreateSecret stores a new secret. It never replaces one: a name that is
// already in use is a conflict, and the stored value changes only through
// UpdateSecret.
func (s *Service) CreateSecret(ctx context.Context, name, value string) (*Secret, error) {
	name = strings.TrimSpace(name)
	if err := requireWorkflowValues("name", name, "value", value); err != nil {
		return nil, err
	}
	if err := validateResourceName(name); err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	now := time.Now()
	sec := &Secret{
		ID: uuid.New().String(), Name: name, Value: value,
		TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		CreatedAt: now, UpdatedAt: now,
	}
	enc, err := s.crypto().Encrypt(value, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	if err := s.repo().CreateSecret(ctx, sec, enc); err != nil {
		return nil, secretNameTaken(err, name)
	}
	return sec, nil
}

// UpdateSecret renames a secret and/or replaces its value; a blank member
// keeps what is stored. Renaming onto the name of another secret is a conflict.
func (s *Service) UpdateSecret(ctx context.Context, id, name, value string) (*Secret, error) {
	name = strings.TrimSpace(name)
	if name == "" && value == "" {
		return nil, errNothingToUpdate
	}
	if err := validateResourceName(name); err != nil {
		return nil, err
	}
	enc := ""
	if value != "" {
		var err error
		enc, err = s.crypto().Encrypt(value, tenant.FromContext(ctx).CompanyID)
		if err != nil {
			return nil, err
		}
	}
	if err := s.repo().UpdateSecret(ctx, id, name, enc); err != nil {
		return nil, secretNameTaken(err, name)
	}
	return s.repo().GetSecret(ctx, id)
}

func (s *Service) DeleteSecret(ctx context.Context, id string) error {
	return s.repo().DeleteSecret(ctx, id)
}

func (s *Service) GetSecret(ctx context.Context, id string) (*Secret, error) {
	return s.repo().GetSecret(ctx, id)
}

func (s *Service) GetEndpointTrigger(ctx context.Context, workflowID string) (*WorkflowTriggerRow, error) {
	if err := validateWorkflowID(workflowID); err != nil {
		return nil, err
	}
	return s.repo().GetEndpointTrigger(ctx, workflowID)
}

package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// clientDocumentID is the id a new document is recorded under: the client's
// (a UUID it keeps across retries) or a new one.
func clientDocumentID(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return uuid.New().String(), nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", apperr.Validation("id must be a UUID")
	}
	return id.String(), nil
}

// recordedStatus is the status of the company's entity row with this id, if
// one was recorded: a retried create (its response lost) answers with it.
// Two retries racing past it meet the primary key, so neither duplicates.
func (s *DefaultService) recordedStatus(ctx context.Context, resolved tenant.ResolvedScope, entity, id string) (string, bool, error) {
	rows, _, err := s.deps.CRUD.List(ctx, entity, scopedEntityFilter(resolved, id), 1, 0)
	if err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}
	return strings.ToLower(strings.TrimSpace(conv.AsString(rows[0]["status"]))), true, nil
}

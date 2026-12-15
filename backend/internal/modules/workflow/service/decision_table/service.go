package decision_table

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Rules tells the service what it needs to know about the logic catalog.
type Rules struct {
	// Exists reports whether a logic key is in the catalog.
	Exists func(logicKey string) bool
	// TableOnly reports a rule that is one decision table and nothing else;
	// such a rule holds at most one table.
	TableOnly func(logicKey string) bool
	// Enrich adds to an input what production adds before a rule's table
	// reads it, so a table tried out here takes the path production would.
	Enrich func(logicKey string, input map[string]any) map[string]any
}

// InputValidator validates logic input payloads before evaluation.
type InputValidator interface {
	ValidateLogicInput(logicKey string, input map[string]any) error
}

// Service handles decision-table CRUD and evaluation.
type Service struct {
	repo     Repository
	rules    Rules
	notFound error
}

// NewService wires a decision-table service over the repository.
func NewService(repo Repository, rules Rules, notFound error) *Service {
	return &Service{repo: repo, rules: rules, notFound: notFound}
}

func (s *Service) notFoundErr() error {
	if s.notFound != nil {
		return s.notFound
	}
	return errors.New("decision table not found")
}

func (s *Service) ruleExists(logicKey string) bool {
	return s.rules.Exists == nil || s.rules.Exists(logicKey)
}

// ListDecisionTables returns decision tables for a logic key.
func (s *Service) ListDecisionTables(ctx context.Context, logicKey string) ([]DecisionTable, error) {
	logicKey = normalizeDecisionTableToken(logicKey)
	if !s.ruleExists(logicKey) {
		return nil, s.notFoundErr()
	}
	return s.repo.ListDecisionTables(ctx, logicKey)
}

// GetDecisionTable returns a single decision table by id.
func (s *Service) GetDecisionTable(ctx context.Context, id string) (*DecisionTable, error) {
	id = normalizeDecisionTableToken(id)
	if id == "" {
		return nil, s.notFoundErr()
	}
	return s.repo.GetDecisionTable(ctx, id)
}

// CreateDecisionTable creates a draft table for a logic key. A table-only rule
// holds one table: creating a second one is a conflict.
func (s *Service) CreateDecisionTable(ctx context.Context, logicKey string, req UpsertDecisionTableRequest) (*DecisionTable, error) {
	logicKey = normalizeDecisionTableToken(logicKey)
	req = normalizeUpsertDecisionTableRequest(req)
	if !s.ruleExists(logicKey) {
		return nil, s.notFoundErr()
	}
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return nil, apperr.BadRequest("a company is required to edit logic rules")
	}
	content, err := prepareDecisionTableContent(logicKey, req.Content)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	dt := &DecisionTable{
		ID:          uuid.New().String(),
		LogicKey:    logicKey,
		Name:        req.Name,
		Description: req.Description,
		Content:     content,
		DraftStatus: "draft",
		TenantID:    scope.TenantID,
		CompanyID:   scope.CompanyID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	create := s.repo.CreateDecisionTable
	if s.rules.TableOnly != nil && s.rules.TableOnly(logicKey) {
		create = s.repo.CreateSoleDecisionTable
	}
	if err := create(ctx, dt); err != nil {
		return nil, err
	}
	return dt, nil
}

// UpdateDecisionTable updates a draft table. When the request names the
// version it was based on, a table that has moved on is a conflict.
func (s *Service) UpdateDecisionTable(ctx context.Context, id string, req UpsertDecisionTableRequest) (*DecisionTable, error) {
	id = normalizeDecisionTableToken(id)
	if id == "" {
		return nil, s.notFoundErr()
	}
	existing, err := s.repo.GetDecisionTable(ctx, id)
	if err != nil {
		return nil, err
	}
	content, err := prepareDecisionTableContent(existing.LogicKey, req.Content)
	if err != nil {
		return nil, err
	}
	applyDecisionTableUpdate(existing, req, content, time.Now())
	if req.Version != nil {
		err = s.repo.UpdateDecisionTableIfVersion(ctx, existing, *req.Version)
	} else {
		err = s.repo.UpdateDecisionTable(ctx, existing)
	}
	if err != nil {
		return nil, err
	}
	return existing, nil
}

// DeleteDecisionTable soft-deletes a decision table.
func (s *Service) DeleteDecisionTable(ctx context.Context, id string) error {
	id = normalizeDecisionTableToken(id)
	if id == "" {
		return s.notFoundErr()
	}
	return s.repo.DeleteDecisionTable(ctx, id)
}

// EvaluateDecisionDraft evaluates a decision document for logicKey that is
// not stored (the editor's unsaved draft) against input, with its trace. The
// document is held to what a stored table is: the node types the platform
// runs and the input the rule accepts.
func (s *Service) EvaluateDecisionDraft(ctx context.Context, logicKey string, content []byte, input map[string]any, validator InputValidator) (*EvaluateDecisionTableResponse, error) {
	logicKey = strings.TrimSpace(logicKey)
	if logicKey == "" {
		return nil, apperr.BadRequest("a business rule is required")
	}
	if s.rules.Exists != nil && !s.rules.Exists(logicKey) {
		return nil, s.notFoundErr()
	}
	if len(content) > maxDraftDocumentBytes {
		return nil, apperr.BadRequest("the decision document is too large to evaluate")
	}
	input = normalizeDecisionTableInput(input)
	if validator != nil {
		if err := validator.ValidateLogicInput(logicKey, input); err != nil {
			return nil, apperr.BadRequest("invalid input: " + err.Error())
		}
	}
	jdm := content
	if len(strings.TrimSpace(string(jdm))) == 0 || string(jdm) == "null" {
		jdm = []byte(emptyJDM)
	}
	return s.explain(logicKey, jdm, input)
}

// maxDraftDocumentBytes bounds an unsaved document sent for evaluation; a
// decision tree an author builds by hand is a few kilobytes.
const maxDraftDocumentBytes = 256 << 10

// explain evaluates an author's document on the input production would give
// the rule's tables.
func (s *Service) explain(logicKey string, jdm []byte, input map[string]any) (*EvaluateDecisionTableResponse, error) {
	if s.rules.Enrich != nil {
		input = s.rules.Enrich(logicKey, input)
	}
	explained, err := logic.NewZen().Explain(jdm, input)
	switch {
	case errors.Is(err, logic.ErrDecisionBusy):
		return nil, apperr.RateLimited(err.Error())
	case err != nil:
		return nil, apperr.Validation("decision evaluation failed: " + err.Error())
	}
	return &EvaluateDecisionTableResponse{Result: explained.Result, Trace: explained.Trace, Duration: explained.Duration}, nil
}

// EvaluateDecisionTable evaluates the draft of a decision table against input.
func (s *Service) EvaluateDecisionTable(ctx context.Context, id string, input map[string]any, validator InputValidator) (*EvaluateDecisionTableResponse, error) {
	id = normalizeDecisionTableToken(id)
	if id == "" {
		return nil, s.notFoundErr()
	}
	input = normalizeDecisionTableInput(input)
	dt, err := s.repo.GetDecisionTable(ctx, id)
	if err != nil {
		return nil, err
	}
	if validator != nil {
		if err := validator.ValidateLogicInput(dt.LogicKey, input); err != nil {
			return nil, apperr.BadRequest("invalid input: " + err.Error())
		}
	}
	jdm := dt.Content
	if len(jdm) == 0 {
		jdm = []byte(emptyJDM)
	}
	return s.explain(dt.LogicKey, jdm, input)
}

package logic

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Page size of process-run lists. A request above the maximum is served with
// the maximum; further runs are reached through the page cursor.
const (
	ProcessRunListDefaultLimit = 50
	ProcessRunListMaxLimit     = 200
)

// ProcessRunListQuery selects one page of process runs, newest first.
type ProcessRunListQuery struct {
	// LogicKey and Status narrow the list when non-empty.
	LogicKey string
	Status   string
	Limit    int
	// Cursor is the NextCursor of the previous page ("" for the first page).
	Cursor string
}

// ProcessRunPage is one page of process runs. NextCursor is empty on the last
// page.
type ProcessRunPage struct {
	Runs       []LogicProcessRun `json:"runs"`
	NextCursor string            `json:"nextCursor,omitempty"`
}

// ListLogicProcessRuns returns one page of the caller's process runs, newest
// first.
func (s *Service) ListLogicProcessRuns(ctx context.Context, query ProcessRunListQuery) (*ProcessRunPage, error) {
	if query.Status != "" && !isProcessRunStatus(query.Status) {
		return nil, apperr.BadRequest(fmt.Sprintf("unknown process run status %q", query.Status))
	}
	before, err := decodeProcessRunCursor(query.Cursor)
	if err != nil {
		return nil, apperr.BadRequest("invalid process run list cursor")
	}
	limit := processRunListLimit(query.Limit)
	// One row beyond the page tells whether another page follows.
	recs, err := s.repo.ListLogicProcessRuns(ctx, wftypes.ProcessRunFilter{
		LogicKey: query.LogicKey, Status: query.Status, Before: before, Limit: limit + 1,
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "workflow.logic.process.list_runs_failed", "workflow.logic.process.ListLogicProcessRuns", "list_runs", err)
	}
	page := &ProcessRunPage{}
	if len(recs) > limit {
		recs = recs[:limit]
		last := recs[limit-1]
		page.NextCursor = encodeProcessRunCursor(wftypes.ProcessRunPosition{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	page.Runs = make([]LogicProcessRun, len(recs))
	for i := range recs {
		page.Runs[i] = *logicProcessRunFromRecord(&recs[i])
	}
	return page, nil
}

func isProcessRunStatus(status string) bool {
	switch status {
	case logicProcessStatusPending, logicProcessStatusRunning, logicProcessStatusWaiting,
		logicProcessStatusCompleted, logicProcessStatusFailed, logicProcessStatusCancelled:
		return true
	default:
		return false
	}
}

func processRunListLimit(requested int) int {
	switch {
	case requested <= 0:
		return ProcessRunListDefaultLimit
	case requested > ProcessRunListMaxLimit:
		return ProcessRunListMaxLimit
	default:
		return requested
	}
}

// A list cursor is the position of the last run of a page, opaque to clients.
const processRunCursorSeparator = "|"

func encodeProcessRunCursor(pos wftypes.ProcessRunPosition) string {
	raw := pos.CreatedAt.UTC().Format(time.RFC3339Nano) + processRunCursorSeparator + pos.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeProcessRunCursor(cursor string) (*wftypes.ProcessRunPosition, error) {
	if cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, fmt.Errorf("decode cursor: %w", err)
	}
	createdAt, id, ok := strings.Cut(string(raw), processRunCursorSeparator)
	if !ok || id == "" {
		return nil, fmt.Errorf("cursor has no run id")
	}
	at, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse cursor time: %w", err)
	}
	return &wftypes.ProcessRunPosition{CreatedAt: at, ID: id}, nil
}

package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	edgeFunctionsPluginID = "edge_functions"
	edgeHandleEntryPoint  = "\n;if (typeof handle === \"function\") { return handle(json); }"
)

// EdgeFunctionSummary is the read-only catalog metadata of a tenant's
// serverless edge function.
type EdgeFunctionSummary struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	Active       bool      `json:"active"`
	ScriptSHA256 string    `json:"scriptSha256"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type edgeFunctionRecord struct {
	id          string
	name        string
	description string
	scriptBody  string
	active      bool
	contentHash string
	updatedAt   time.Time
}

func hashEdgeScript(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func (s *Service) requireEdgeFunctionsModule(ctx context.Context) error {
	if s.pluginEnabled == nil {
		return nil
	}
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if tenantID == "" {
		return nil
	}
	enabled, err := s.pluginEnabled(ctx, tenantID, edgeFunctionsPluginID)
	if err != nil {
		return fmt.Errorf("check %s module: %w", edgeFunctionsPluginID, err)
	}
	if !enabled {
		return apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled,
			"Edge Functions module is disabled for this workspace")
	}
	return nil
}

// ListEdgeFunctions lists all serverless edge functions in the caller's tenant.
func (s *Service) ListEdgeFunctions(ctx context.Context) ([]EdgeFunctionSummary, error) {
	if s.repo == nil || s.repo.pool == nil {
		return []EdgeFunctionSummary{}, nil
	}
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if tenantID == "" {
		return []EdgeFunctionSummary{}, nil
	}
	const q = `SELECT id::text, name, COALESCE(description, ''), script_body, COALESCE(active, false),
		COALESCE(content_hash, ''), updated_at
		FROM serverless_functions
		WHERE tenant_id = $1
		ORDER BY lower(name) ASC, updated_at DESC`
	rows, err := s.repo.pool.Query(ctx, q, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list edge functions: %w", err)
	}
	defer rows.Close()

	out := make([]EdgeFunctionSummary, 0)
	for rows.Next() {
		var rec edgeFunctionRecord
		if err := rows.Scan(&rec.id, &rec.name, &rec.description, &rec.scriptBody, &rec.active, &rec.contentHash, &rec.updatedAt); err != nil {
			return nil, err
		}
		digest := rec.contentHash
		if digest == "" {
			digest = hashEdgeScript(rec.scriptBody)
		}
		out = append(out, EdgeFunctionSummary{
			ID:           rec.id,
			Name:         rec.name,
			Description:  rec.description,
			Active:       rec.active,
			ScriptSHA256: digest,
			UpdatedAt:    rec.updatedAt,
		})
	}
	return out, rows.Err()
}

func (s *Service) loadEdgeFunctionsByName(ctx context.Context, name string, activeOnly bool) ([]edgeFunctionRecord, error) {
	if s.repo == nil || s.repo.pool == nil {
		return nil, apperr.ServiceUnavailable("edge functions storage is not configured")
	}
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if tenantID == "" {
		return nil, apperr.Unauthorized("tenant scope required")
	}
	q := `SELECT id::text, name, COALESCE(description, ''), script_body, COALESCE(active, false),
		COALESCE(content_hash, ''), updated_at
		FROM serverless_functions
		WHERE tenant_id = $1 AND name = $2`
	if activeOnly {
		q += ` AND active = true`
	}
	q += ` ORDER BY active DESC, updated_at DESC LIMIT 2`
	rows, err := s.repo.pool.Query(ctx, q, tenantID, name)
	if err != nil {
		return nil, fmt.Errorf("load edge function %q: %w", name, err)
	}
	defer rows.Close()

	var out []edgeFunctionRecord
	for rows.Next() {
		var rec edgeFunctionRecord
		if err := rows.Scan(&rec.id, &rec.name, &rec.description, &rec.scriptBody, &rec.active, &rec.contentHash, &rec.updatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// CheckEdgeFunctionPublished verifies that the named edge function exists,
// belongs to an enabled Edge Functions module, is published (active), and is
// unambiguous by name.
func (s *Service) CheckEdgeFunctionPublished(ctx context.Context, name string) (EdgeFunctionSummary, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return EdgeFunctionSummary{}, apperr.Validation("functionName is required")
	}
	if err := s.requireEdgeFunctionsModule(ctx); err != nil {
		return EdgeFunctionSummary{}, err
	}
	rows, err := s.loadEdgeFunctionsByName(ctx, name, true)
	if err != nil {
		return EdgeFunctionSummary{}, err
	}
	if len(rows) == 0 {
		return EdgeFunctionSummary{}, apperr.NotFound("serverless_functions", name)
	}
	if len(rows) > 1 {
		return EdgeFunctionSummary{}, apperr.Conflict("more than one published edge function is named " + name + "; rename or unpublish one")
	}
	rec := rows[0]
	digest := rec.contentHash
	if digest == "" {
		digest = hashEdgeScript(rec.scriptBody)
	}
	return EdgeFunctionSummary{
		ID:           rec.id,
		Name:         rec.name,
		Description:  rec.description,
		Active:       rec.active,
		ScriptSHA256: digest,
		UpdatedAt:    rec.updatedAt,
	}, nil
}

// InvokeEdgeFunction executes a published (active) serverless edge function in
// the sandboxed JS executor and returns its output plus script provenance.
func (s *Service) InvokeEdgeFunction(ctx context.Context, name string, payload map[string]any) (nodes.EdgeFunctionResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nodes.EdgeFunctionResult{}, apperr.Validation("functionName is required")
	}
	if err := s.requireEdgeFunctionsModule(ctx); err != nil {
		return nodes.EdgeFunctionResult{}, err
	}
	rows, err := s.loadEdgeFunctionsByName(ctx, name, true)
	if err != nil {
		return nodes.EdgeFunctionResult{}, err
	}
	if len(rows) == 0 {
		return nodes.EdgeFunctionResult{}, fmt.Errorf("edge function %q is not published or does not exist", name)
	}
	if len(rows) > 1 {
		return nodes.EdgeFunctionResult{}, apperr.Conflict("more than one published edge function is named " + name + "; rename or unpublish one")
	}
	return s.execEdgeRecord(ctx, rows[0], payload, "published")
}

// InvokeEdgeFunctionForTest runs the published edge function if present, or
// previews the most recently updated draft when running a workflow test run.
func (s *Service) InvokeEdgeFunctionForTest(ctx context.Context, name string, payload map[string]any) (nodes.EdgeFunctionResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nodes.EdgeFunctionResult{}, apperr.Validation("functionName is required")
	}
	if err := s.requireEdgeFunctionsModule(ctx); err != nil {
		return nodes.EdgeFunctionResult{}, err
	}
	rows, err := s.loadEdgeFunctionsByName(ctx, name, true)
	if err != nil {
		return nodes.EdgeFunctionResult{}, err
	}
	if len(rows) == 1 {
		return s.execEdgeRecord(ctx, rows[0], payload, "published")
	}
	if len(rows) > 1 {
		return nodes.EdgeFunctionResult{}, apperr.Conflict("more than one published edge function is named " + name + "; rename or unpublish one")
	}
	drafts, err := s.loadEdgeFunctionsByName(ctx, name, false)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nodes.EdgeFunctionResult{}, err
	}
	if len(drafts) == 0 {
		return nodes.EdgeFunctionResult{}, fmt.Errorf("edge function %q does not exist", name)
	}
	return s.execEdgeRecord(ctx, drafts[0], payload, "draft")
}

func (s *Service) execEdgeRecord(ctx context.Context, rec edgeFunctionRecord, payload map[string]any, source string) (nodes.EdgeFunctionResult, error) {
	if strings.TrimSpace(rec.scriptBody) == "" {
		return nodes.EdgeFunctionResult{}, apperr.Validation("edge function script is empty")
	}
	digest := hashEdgeScript(rec.scriptBody)
	logging.InfraEvent(ctx, slog.LevelInfo, "workflow.edge_function.invoked",
		slog.String("module", "workflow"),
		slog.String("function_id", rec.id),
		slog.String("function_name", rec.name),
		slog.String("script_sha256", digest),
		slog.String("source", source),
	)
	out, execErr := scripting.NewJSExecutor().Run(ctx, rec.scriptBody+edgeHandleEntryPoint, payload)
	res := nodes.EdgeFunctionResult{
		FunctionID:   rec.id,
		FunctionName: rec.name,
		ScriptSHA256: digest,
		Source:       source,
	}
	if execErr != nil {
		res.Error = execErr.Error()
		//nolint:nilerr // edge adapter reports failure in result.Error
		return res, nil
	}
	res.Result = out
	return res, nil
}

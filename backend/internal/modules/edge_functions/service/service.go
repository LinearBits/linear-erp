package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/edge_functions/types"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scriptHash returns the hex-encoded SHA-256 of a function's script body. It is
// logged on every execution so the audit trail records exactly which code ran.
func scriptHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// handleEntryPoint calls the handle(input) function the studio's starters
// define, with the payload, when the script itself returned nothing. A script
// that returns its result directly never reaches it.
const handleEntryPoint = "\n;if (typeof handle === \"function\") { return handle(json); }"

func withHandleEntryPoint(script string) string {
	return script + handleEntryPoint
}

type defaultService struct {
	crud.Service
	deps pluginkit.ServiceDeps
	exec *scripting.JSExecutor
}

func NewService(deps pluginkit.ServiceDeps) types.Service {
	cfg := crud.EntityConfigWithNormalizers(
		"ServerlessFunction",
		"edge_functions",
		NormalizeServerlessFunctionCreate,
		NormalizeServerlessFunctionUpdate,
	)
	gate := publishGate{load: storedFunctionLoader(deps), canPublish: callerCanPublish}
	cfg.NormalizeUpdate = gate.normalizeUpdate
	return &defaultService{
		Service: crud.NewCompositeServiceFromDeps(cfg, deps),
		deps:    deps,
		exec:    scripting.NewJSExecutor(),
	}
}

func (s *defaultService) notifyChange(ctx context.Context, id string) {
	scope := tenant.FromContext(ctx)
	changenotify.Publish(ctx, s.deps.DB, changenotify.Event{
		Kind:     changenotify.KindEdgeFunction,
		TenantID: scope.TenantID,
		ID:       id,
	})
}

func (s *defaultService) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	created, err := s.Service.Create(ctx, data)
	if err == nil {
		id, _ := created["id"].(string)
		s.notifyChange(ctx, id)
	}
	return created, err
}

func (s *defaultService) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	updated, err := s.Service.Update(ctx, id, data)
	if err == nil {
		s.notifyChange(ctx, id)
	}
	return updated, err
}

func (s *defaultService) Delete(ctx context.Context, id string) error {
	err := s.Service.Delete(ctx, id)
	if err == nil {
		s.notifyChange(ctx, id)
	}
	return err
}

func (s *defaultService) InvokeFunction(ctx context.Context, req types.InvokeFunctionRequest) (*types.InvokeFunctionResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.InvokeFunction")
	defer span.End()
	if req.Name == "" {
		return nil, apperr.Validation("name is required")
	}

	// Only a published (active) function runs: an unpublished script body has
	// not been approved and is treated as absent.
	res, _, err := s.List(ctx, map[string]any{"name": req.Name, "active": true}, 2, 0)
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, apperr.NotFound("serverless_functions", req.Name)
	}
	// Names are not unique. With two published functions of one name, which
	// one ran was whatever row the database returned first: refuse instead of
	// running a script the caller may not mean.
	if len(res) > 1 {
		return nil, apperr.Conflict("more than one published function is named " + req.Name + "; rename or unpublish one")
	}
	if active, _ := res[0]["active"].(bool); !active {
		return nil, apperr.Validation("function is not active and cannot be executed")
	}

	scriptBody, _ := res[0]["script_body"].(string)
	if scriptBody == "" {
		return nil, apperr.Validation("script is empty")
	}

	// Audit: record exactly which function id + script hash is about to run.
	funcID, _ := res[0]["id"].(string)
	hash := scriptHash(scriptBody)
	logging.InfraEvent(ctx, slog.LevelInfo, "edge_functions.invoke.started",
		slog.String("module", "edge_functions"),
		slog.String("operation", "invoke"),
		slog.String("failure_location", "edge_functions.service.invoke"),
		slog.String("function_id", funcID),
		slog.String("function_name", req.Name),
		slog.String("script_sha256", hash),
	)

	out, execErr := s.exec.Run(ctx, withHandleEntryPoint(scriptBody), req.Payload)
	if execErr != nil {
		return &types.InvokeFunctionResponse{
			Error:        execErr.Error(),
			FunctionID:   funcID,
			ScriptSHA256: hash,
			Source:       "published",
		}, nil
	}

	return &types.InvokeFunctionResponse{
		Result:       out,
		FunctionID:   funcID,
		ScriptSHA256: hash,
		Source:       "published",
	}, nil
}

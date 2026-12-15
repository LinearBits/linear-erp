package pluginkit

import (
	"context"
	"errors"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// AIFromRegistry returns an AIPort that resolves CapAI through registry on
// every call.
func AIFromRegistry(registry ServiceRegistry) plugincaps.AIPort {
	return &aiProxy{registry: registry}
}

type aiProxy struct {
	registry ServiceRegistry
}

func (p *aiProxy) resolve(ctx context.Context) (plugincaps.AIPort, error) {
	return ResolveCapability(ctx, p.registry, AICapability)
}

func (p *aiProxy) GenerateSimple(ctx context.Context, prompt, systemPrompt, model string) (string, string, string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "aiProxy.GenerateSimple")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return "", "", "", err
	}
	return port.GenerateSimple(ctx, prompt, systemPrompt, model)
}

func (p *aiProxy) GenerateImage(ctx context.Context, prompt string) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "aiProxy.GenerateImage")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.GenerateImage(ctx, prompt)
}

// GetProvider reports the configured provider name, or "" when the AI
// capability is not available to the caller.
func (p *aiProxy) GetProvider(ctx context.Context) string {
	port, err := p.resolve(ctx)
	if err != nil {
		if !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ai_proxy.resolve_failed",
				logging.ErrorAttr(err),
				slog.String("capability", string(AICapability)),
				slog.String(logging.FieldFailureLocation, "aiProxy.GetProvider"),
				slog.String(logging.FieldFailureStep, "resolve"),
			)
		}
		return ""
	}
	return port.GetProvider(ctx)
}

// Generate forwards a full text request to the AI capability.
func (p *aiProxy) Generate(ctx context.Context, req plugincaps.AITextRequest) (plugincaps.AITextResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "aiProxy.Generate")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.AITextResponse{}, err
	}
	text, ok := port.(plugincaps.AITextPort)
	if !ok {
		return plugincaps.AITextResponse{}, errors.New("the AI capability does not support text requests with options")
	}
	return text.Generate(ctx, req)
}

var (
	_ plugincaps.AIPort     = (*aiProxy)(nil)
	_ plugincaps.AITextPort = (*aiProxy)(nil)
)

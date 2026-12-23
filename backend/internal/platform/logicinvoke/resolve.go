package logicinvoke

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// Source identifies which tier supplied the logic definition.
type Source string

const (
	SourceNone     Source = ""
	SourceCompany  Source = "company"
	SourceTenant   Source = "tenant"
	SourcePlatform Source = "platform"
	SourceRuntime  Source = "runtime"
	SourceEmbed    Source = "embed"
)

// Own reports a rule somebody here wrote: the company's own revision, or the
// workspace's. The platform's default row is the example they start from, so a
// rule that costs customers money, or gives them some, acts only on this.
func (s Source) Own() bool { return s == SourceCompany || s == SourceTenant }

// Options configures a logic resolve call.
type Options struct {
	// RequireFeatureFlag when true applies LogicKeyFeatureFlags gating (default true).
	RequireFeatureFlag bool
	// TableID optionally pins a decision table for evaluation.
	TableID string
}

// ResolveResult is the outcome of logicinvoke.Resolve.
type ResolveResult struct {
	Output    map[string]any
	UsedLogic bool
	Source    Source
	Trace     map[string]any
	Error     string
}

// Resolve runs a logic key through the engine on what production runs: the
// company's published revision, else the tenant's template, else the platform
// template (a row the workflow module writes at boot from its embedded
// defaults). There is no further fallback: a rule nobody published fails with
// an error here and the caller applies its built-in policy.
// Returns UsedLogic=false when the engine is unavailable or feature-flagged off.
// Callers for pure policy keys should not substitute Go defaults when UsedLogic is true but Output is empty.
func Resolve(ctx context.Context, logicKey string, input map[string]any, opts Options) ResolveResult {
	if !runner.Available() {
		return ResolveResult{}
	}
	if opts.RequireFeatureFlag && !features.LogicKeyEnabled(ctx, logicKey) {
		return ResolveResult{}
	}
	if input == nil {
		input = map[string]any{}
	}

	res, err := runner.Execute(ctx, logicKey, input, opts.TableID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "logicinvoke.resolve.execute_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "logicinvoke.Resolve"),
			slog.String(logging.FieldFailureStep, "execute"),
			slog.String("logic_key", logicKey),
		)
		return ResolveResult{Error: err.Error(), UsedLogic: true}
	}
	if res == nil {
		return ResolveResult{}
	}

	out := ResolveResult{
		Output:    res.Output,
		UsedLogic: true,
		Trace:     res.Trace,
		Source:    sourceFromTrace(res.Trace),
		Error:     res.Error,
	}
	if out.Source == SourceNone && len(res.Output) > 0 && res.Error == "" {
		out.Source = SourceEmbed
	}
	recordDecision(ctx, logicKey, out)
	return out
}

// ResolveOptional is like Resolve but returns (result, ok=false) when logic cannot run.
func ResolveOptional(ctx context.Context, logicKey string, input map[string]any) (ResolveResult, bool) {
	r := Resolve(ctx, logicKey, input, Options{RequireFeatureFlag: true})
	if !r.UsedLogic && r.Error == "" {
		return ResolveResult{}, false
	}
	return r, true
}

func sourceFromTrace(trace map[string]any) Source {
	if trace == nil {
		return SourceNone
	}
	raw, _ := trace["source"].(string)
	switch Source(raw) {
	case SourceCompany, SourceTenant, SourcePlatform, SourceRuntime, SourceEmbed:
		return Source(raw)
	default:
		return SourceNone
	}
}

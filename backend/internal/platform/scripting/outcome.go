package scripting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/dop251/goja"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (e *JSExecutor) classifyErr(ctx context.Context, err error, scriptBytes int, start time.Time) error {
	elapsed := time.Since(start)
	scriptExecutionDuration.Observe(elapsed.Seconds())

	var interruptErr *goja.InterruptedError
	if errors.As(err, &interruptErr) {
		switch interruptErr.Value() {
		case ErrTimeout:
			scriptExecutionsTotal.WithLabelValues("timeout").Inc()
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"scripting.execution.timed_out",
				slog.Int("script_bytes", scriptBytes),
				slog.Duration("duration", elapsed),
				slog.String(logging.FieldFailureLocation, "scripting.classifyErr"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				slog.String("module", "scripting"),
				slog.String("operation", "execution"),
			)
			return ErrTimeout
		case ErrMemoryLimit:
			scriptExecutionsTotal.WithLabelValues("memory").Inc()
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"scripting.execution.memory_limit_exceeded",
				slog.Int("script_bytes", scriptBytes),
				slog.Duration("duration", elapsed),
				slog.String(logging.FieldFailureLocation, "scripting.classifyErr"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				slog.String("module", "scripting"),
				slog.String("operation", "execution"),
			)
			return ErrMemoryLimit
		}
		if errVal, ok := interruptErr.Value().(error); ok {
			scriptExecutionsTotal.WithLabelValues("error").Inc()
			logging.LogInfraFailure(ctx, "scripting.execution.interrupted", "scripting.classifyErr", "interrupt_error", errVal)
			return errVal
		}
		scriptExecutionsTotal.WithLabelValues("error").Inc()
		err = fmt.Errorf("interrupted: %v", interruptErr.Value())
		logging.LogInfraFailure(ctx, "scripting.execution.interrupted", "scripting.classifyErr", "interrupt_value", err)
		return err
	}

	var stackErr *goja.StackOverflowError
	if errors.As(err, &stackErr) {
		scriptExecutionsTotal.WithLabelValues("stackoverflow").Inc()
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"scripting.execution.call_stack_overflow",
			slog.Int("script_bytes", scriptBytes),
			slog.Duration("duration", elapsed),
			slog.String(logging.FieldFailureLocation, "scripting.classifyErr"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("module", "scripting"),
			slog.String("operation", "execution"),
		)
		return err
	}

	if errors.Is(err, errScriptPanic) {
		scriptExecutionsTotal.WithLabelValues("panic").Inc()
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"scripting.execution.panic",
			logging.ErrorAttr(err),
			slog.Int("script_bytes", scriptBytes),
			slog.Duration("duration", elapsed),
			slog.String(logging.FieldFailureLocation, "scripting.classifyErr"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("module", "scripting"),
			slog.String("operation", "execution"),
		)
		return err
	}

	scriptExecutionsTotal.WithLabelValues("error").Inc()
	logging.InfraEvent(
		ctx, slog.LevelError, "scripting.execution.failed",
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "scripting.classifyErr"),
		slog.String(logging.FieldFailureStep, "runtime_error"),
		slog.Int("script_bytes", scriptBytes),
		slog.Duration("duration", elapsed),
	)
	return err
}

func normalizeExport(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		err = fmt.Errorf("marshal result: %w", err)
		logging.LogInfraFailure(logging.RootContext("scripting", "normalize"), "scripting.normalize.marshal_failed", "scripting.normalizeExport", "marshal", err)
		return nil, err
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		err = fmt.Errorf("normalize result: %w", err)
		logging.LogInfraFailure(logging.RootContext("scripting", "normalize"), "scripting.normalize.unmarshal_failed", "scripting.normalizeExport", "unmarshal", err)
		return nil, err
	}
	// Re-marshal with sorted keys for deterministic output so downstream nodes
	// receive a stable payload shape regardless of map iteration order.
	// GAP-157: scripting exported JSON normalization.
	sorted, err := marshalSortedKeys(out)
	if err != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return out, nil // best-effort: return unsorted rather than failing
	}
	var stable any
	if err := json.Unmarshal(sorted, &stable); err != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return out, nil
	}
	return stable, nil
}

// marshalSortedKeys produces a JSON encoding with object keys sorted
// alphabetically at every level of the document.
func marshalSortedKeys(v any) ([]byte, error) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var buf bytes.Buffer
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			kb, err := json.Marshal(k)
			if err != nil {
				return nil, err
			}
			vb, err := marshalSortedKeys(x[k])
			if err != nil {
				return nil, err
			}
			buf.Write(kb)
			buf.WriteByte(':')
			buf.Write(vb)
		}
		buf.WriteByte('}')
		return buf.Bytes(), nil
	case []any:
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i, elem := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			eb, err := marshalSortedKeys(elem)
			if err != nil {
				return nil, err
			}
			buf.Write(eb)
		}
		buf.WriteByte(']')
		return buf.Bytes(), nil
	default:
		return json.Marshal(v)
	}
}

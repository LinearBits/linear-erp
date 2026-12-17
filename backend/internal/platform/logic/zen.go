package logic

import (
	"encoding/json"
	"errors"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Zen evaluates JDM decision tables (MIT).
type Zen struct{}

func NewZen() *Zen {
	return &Zen{}
}

// Evaluate runs a JDM document against input and returns the decision output.
// Compiled decisions are reused from a bounded, refcounted LRU cache keyed by
// document content hash so repeated evaluations skip engine initialization,
// JDM validation, and graph compilation.
func (z *Zen) Evaluate(jdmJSON []byte, input map[string]any) (map[string]any, error) {
	// A number the engine cannot hold is the caller's input, not an infrastructure failure.
	safeInput, err := engineInput(input)
	if err != nil {
		return nil, err
	}
	entry, err := defaultDecisionCache.acquire(jdmJSON)
	if err != nil {
		var createErr *createDecisionError
		if errors.As(err, &createErr) {
			ctx := logging.RootContext("logic", "zen")
			return nil, logging.LogInfraErrorAndReturn(ctx, "logic.zen.create_decision_failed", "logic.Zen.Evaluate", "create_decision", createErr.err)
		}
		return nil, err
	}
	return withZenDeadlineCleanup(entry.release, func() (map[string]any, error) {
		return evaluateCompiledZen(entry, safeInput)
	})
}

func evaluateCompiledZen(entry *compiledDecision, safeInput json.RawMessage) (map[string]any, error) {
	ctx := logging.RootContext("logic", "zen")
	result, err := entry.decision.Evaluate([]byte(safeInput))
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "logic.zen.evaluate_failed", "logic.Zen.Evaluate", "evaluate", err)
	}
	var out map[string]any
	if err := json.Unmarshal(result.Result, &out); err != nil {
		var scalar any
		if err2 := json.Unmarshal(result.Result, &scalar); err2 != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "logic.zen.result_parse_failed", "logic.Zen.Evaluate", "parse", err)
		}
		return map[string]any{"result": scalar}, nil
	}
	return out, nil
}

// ValidateJDM checks that JDM bytes parse as a valid zen-go decision document.
// A document the engine rejects is the author's input, not an infrastructure
// failure, so the error goes back to the caller without an error log.
func (z *Zen) ValidateJDM(jdmJSON []byte) error {
	if defaultDecisionCache.contains(jdmJSON) {
		return nil
	}
	if err := checkJDMDocument(jdmJSON); err != nil {
		return err
	}
	decision, err := sharedZenEngine().CreateDecision(jdmJSON)
	if err != nil {
		return err
	}
	decision.Dispose()
	return nil
}

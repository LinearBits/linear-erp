package logic

import (
	"encoding/json"

	zen "github.com/gorules/zen-go"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Zen evaluates JDM decision tables (MIT).
type Zen struct{}

func NewZen() *Zen {
	return &Zen{}
}

// Evaluate runs a JDM document against input and returns the decision output.
func (z *Zen) Evaluate(jdmJSON []byte, input map[string]any) (map[string]any, error) {
	// A number the engine cannot hold is the caller's input, not an infrastructure failure.
	safeInput, err := engineInput(input)
	if err != nil {
		return nil, err
	}
	if err := checkJDMDocument(jdmJSON); err != nil {
		return nil, err
	}
	return withZenDeadline(func() (map[string]any, error) { return evaluateZen(jdmJSON, safeInput) })
}

func evaluateZen(jdmJSON []byte, safeInput json.RawMessage) (map[string]any, error) {
	engine := zen.NewEngine(zen.EngineConfig{})
	defer engine.Dispose()

	ctx := logging.RootContext("logic", "zen")
	decision, err := engine.CreateDecision(jdmJSON)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "logic.zen.create_decision_failed", "logic.Zen.Evaluate", "create_decision", err)
	}
	defer decision.Dispose()

	result, err := decision.Evaluate([]byte(safeInput))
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
	if err := checkJDMDocument(jdmJSON); err != nil {
		return err
	}
	engine := zen.NewEngine(zen.EngineConfig{})
	defer engine.Dispose()
	decision, err := engine.CreateDecision(jdmJSON)
	if err != nil {
		return err
	}
	decision.Dispose()
	return nil
}

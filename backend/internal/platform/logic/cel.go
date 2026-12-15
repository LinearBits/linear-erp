package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// celDefaultCostLimit caps evaluation cost (~number of operations) to prevent
// a tenant-supplied expression from pinning CPU for an extended period (DoS).
// 1,000,000 cost units ≈ a few million simple operations; complex string or
// list operations consume more per unit. Adjust based on observed usage.
const celDefaultCostLimit uint64 = 1_000_000

// celDefaultTimeout is the wall-clock deadline applied to each CEL evaluation.
const celDefaultTimeout = 5 * time.Second

// celInterruptCheckFrequency is how many comprehension iterations run between
// two looks at the evaluation's context. Without it a program never looks, and
// neither the deadline above nor the caller's cancellation stops it.
const celInterruptCheckFrequency = 100

// CEL evaluates Common Expression Language formulas (Apache-2.0).
type CEL struct {
	env *cel.Env
}

// NewCEL builds a CEL environment with input bound as a dynamic variable.
func NewCEL() (*CEL, error) {
	env, err := cel.NewEnv(
		cel.Variable("input", cel.DynType),
		cel.CrossTypeNumericComparisons(true),
	)
	if err != nil {
		err = fmt.Errorf("cel env: %w", err)
		logging.LogInfraFailure(logging.RootContext("logic", "cel"), "logic.cel.env_failed", "logic.NewCEL", "new_env", err)
		return nil, err
	}
	return &CEL{env: env}, nil
}

// Eval evaluates expression against vars map (typically includes "input"),
// under a cost limit and wall-clock timeout so a tenant-supplied expression
// cannot pin the CPU.
func (c *CEL) Eval(expression string, vars map[string]any) (any, error) {
	return c.EvalContext(context.Background(), expression, vars)
}

// EvalContext evaluates expression against vars and stops when ctx is cancelled.
// A wall-clock timeout still applies so a tenant-supplied expression cannot pin CPU.
func (c *CEL) EvalContext(ctx context.Context, expression string, vars map[string]any) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ast, iss := c.env.Compile(expression)
	if iss.Err() != nil {
		return nil, fmt.Errorf("cel compile: %w", iss.Err())
	}
	if normalized, ok := NormalizeJSONNumbers(vars).(map[string]any); ok && normalized != nil {
		vars = normalized
	}
	prg, err := c.env.Program(ast, cel.CostLimit(celDefaultCostLimit), cel.InterruptCheckFrequency(celInterruptCheckFrequency), NumericEvalOption())
	if err != nil {
		err = fmt.Errorf("cel program: %w", err)
		logging.LogInfraFailure(logging.RootContext("logic", "cel"), "logic.cel.program_failed", "logic.CEL.Eval", "program", err)
		return nil, err
	}
	evalCtx, cancel := context.WithTimeout(ctx, celDefaultTimeout)
	defer cancel()
	out, _, err := prg.ContextEval(evalCtx, vars)
	if err != nil {
		err = fmt.Errorf("cel eval: %w", err)
		logging.LogInfraFailure(evalCtx, "logic.cel.eval_failed", "logic.CEL.Eval", "context_eval", err)
		return nil, err
	}
	return out.Value(), nil
}

// ValidateJSONSchema validates data against a JSON Schema document (Apache-2.0).
func ValidateJSONSchema(schemaJSON, dataJSON []byte) error {
	schema, err := compileJSONSchema(schemaJSON)
	if err != nil {
		return err
	}
	var data any
	if err := json.Unmarshal(dataJSON, &data); err != nil {
		return fmt.Errorf("invalid data json: %w", err)
	}
	return schema.Validate(data)
}

// CompileJSONSchema checks that schemaJSON is a well-formed JSON Schema document.
func CompileJSONSchema(schemaJSON []byte) error {
	_, err := compileJSONSchema(schemaJSON)
	return err
}

func compileJSONSchema(schemaJSON []byte) (*jsonschema.Schema, error) {
	var schemaDoc any
	if err := json.Unmarshal(schemaJSON, &schemaDoc); err != nil {
		return nil, fmt.Errorf("invalid schema json: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	const url = "linearbits://schema"
	if err := compiler.AddResource(url, schemaDoc); err != nil {
		err = fmt.Errorf("load schema: %w", err)
		logging.LogInfraFailure(logging.RootContext("logic", "jsonschema"), "logic.jsonschema.load_failed", "logic.compileJSONSchema", "add_resource", err)
		return nil, err
	}
	sch, err := compiler.Compile(url)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("logic", "jsonschema"), "logic.jsonschema.compile_failed", "logic.compileJSONSchema", "compile", err)
		return nil, err
	}
	return sch, nil
}

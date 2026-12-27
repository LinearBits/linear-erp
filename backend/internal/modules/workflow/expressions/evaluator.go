package expressions

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"
	"github.com/google/cel-go/common/types/traits"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// EvalContext holds runtime bindings for workflow expressions.
type EvalContext struct {
	JSON map[string]any
	Node map[string]any
	Env  map[string]any
	// Workflow is the running workflow (id, name, active) and Execution the
	// current run (id, mode).
	Workflow  map[string]any
	Execution map[string]any
	Item      map[string]any
	ItemIndex int
	Now       time.Time
	// Entity, User, and Tenant are studio aliases derived from trigger outputs
	// (payload, entityId, actorId, tenantId). Date and Time are the calendar
	// date and clock time of Timestamp, in UTC unless InZone set the company's zone.
	Entity    map[string]any
	User      map[string]any
	Tenant    map[string]any
	Timestamp string
	Date      string
	Time      string

	// prepared is set once the numbers in JSON and Item are normalized and the
	// aliases are filled, so that work is not repeated per expression.
	prepared bool
}

// BuildEvalContext constructs expression bindings from flattened json context,
// per-node outputs, and an optional env parameter map. The studio aliases are
// read from the flattened context; WithTrigger pins them to one node's outputs.
func BuildEvalContext(flatJSON map[string]any, nodeOutputs map[string]map[string]any, env map[string]any) EvalContext {
	ctx := EvalContext{
		JSON: flatJSON,
		Node: buildNodeMap(nodeOutputs),
		Env:  env,
		Now:  time.Now().UTC(),
	}
	if flatJSON != nil {
		if item, ok := flatJSON["item"].(map[string]any); ok {
			ctx.Item = item
		}
	}
	return ctx.prepare()
}

// WithTrigger returns ctx with entity, user, tenant, timestamp, date and time
// read from the trigger node's outputs. Without it a later node that happens
// to emit a "payload" or "timestamp" key would replace the triggering record.
func (ctx EvalContext) WithTrigger(triggerOutputs map[string]any) EvalContext {
	ctx.applyAliases(recordAliases(triggerOutputs))
	return ctx
}

// WithRecord returns ctx with entity read from the record somebody started the
// run for. record is nil when that person may not read it: the run then knows
// its id alone.
func (ctx EvalContext) WithRecord(id string, record map[string]any) EvalContext {
	ctx.Entity = recordAliases(map[string]any{"payload": record, "entityId": id}).entity
	return ctx
}

// prepare normalizes the numeric values CEL reads and fills the aliases.
func (ctx EvalContext) prepare() EvalContext {
	if ctx.prepared {
		return ctx
	}
	ctx.JSON = normalizedMap(ctx.JSON)
	ctx.Item = normalizedMap(ctx.Item)
	if ctx.Node == nil {
		ctx.Node = map[string]any{}
	}
	if ctx.Env == nil {
		ctx.Env = map[string]any{}
	}
	if ctx.Workflow == nil {
		ctx.Workflow = map[string]any{}
	}
	if ctx.Execution == nil {
		ctx.Execution = map[string]any{}
	}
	if ctx.Now.IsZero() {
		ctx.Now = time.Now().UTC()
	}
	if ctx.Entity == nil {
		ctx.applyAliases(recordAliases(ctx.JSON))
	}
	ctx.prepared = true
	return ctx
}

func normalizedMap(m map[string]any) map[string]any {
	if normalized, ok := plogic.NormalizeJSONNumbers(m).(map[string]any); ok && normalized != nil {
		return normalized
	}
	return map[string]any{}
}

func buildNodeMap(outputs map[string]map[string]any) map[string]any {
	out := make(map[string]any, len(outputs))
	for id, nodeOut := range outputs {
		out[id] = map[string]any{"outputs": nodeOut}
	}
	return out
}

// Evaluator compiles and evaluates CEL expressions for workflow templates.
// Compiled CEL programs are cached in progCache to avoid re-compilation of
// the same expression string on every node execution. cel.Program values are
// goroutine-safe after construction so the cache requires no lock beyond the
// sync.Map's own synchronisation.
type Evaluator struct {
	env       *cel.Env
	progCache sync.Map // map[string]*compiled
	// progCount approximates the cache size; the cache is dropped when it
	// passes maxCachedPrograms so arbitrary preview expressions cannot grow
	// process memory without bound.
	progCount atomic.Int64
}

const maxCachedPrograms = 10_000

// compiled is a checked expression ready to evaluate.
type compiled struct {
	program cel.Program
	// paths are the field reads the expression spells out (see fieldPaths);
	// they name the read that failed when the expression hits a missing key.
	paths [][]string
}

var (
	defaultEvaluator     *Evaluator
	defaultEvaluatorOnce sync.Once
	defaultEvaluatorErr  error
)

// DefaultEvaluator returns a process-wide CEL evaluator for workflow expressions.
func DefaultEvaluator() (*Evaluator, error) {
	defaultEvaluatorOnce.Do(func() {
		defaultEvaluator, defaultEvaluatorErr = NewEvaluator()
	})
	return defaultEvaluator, defaultEvaluatorErr
}

// NewEvaluator builds a CEL environment with workflow variable bindings.
func NewEvaluator() (*Evaluator, error) {
	env, err := cel.NewEnv(
		cel.Variable("json", cel.DynType),
		cel.Variable("node", cel.DynType),
		cel.Variable("now", cel.StringType),
		cel.Variable("env", cel.DynType),
		cel.Variable("workflow", cel.DynType),
		cel.Variable("execution", cel.DynType),
		cel.Variable("item", cel.DynType),
		cel.Variable("itemIndex", cel.IntType),
		cel.Variable("entity", cel.DynType),
		cel.Variable("user", cel.DynType),
		cel.Variable("tenant", cel.DynType),
		cel.Variable("timestamp", cel.StringType),
		cel.Variable("date", cel.StringType),
		cel.Variable("time", cel.StringType),
		cel.CrossTypeNumericComparisons(true),
		// Optional field access: entity.?phone is empty when the record has no
		// phone and says so on purpose, where entity.phone is reported as a
		// missing field.
		cel.OptionalTypes(),
		cel.Lib(dateHelperLib{}),
	)
	if err != nil {
		return nil, fmt.Errorf("cel env: %w", err)
	}
	return &Evaluator{env: env}, nil
}

// NormalizeExpression rewrites $name variables to their CEL identifiers
// ($json.amount is json.amount) outside string literals.
func NormalizeExpression(expr string) string {
	expr = strings.TrimSpace(expr)
	var out strings.Builder
	out.Grow(len(expr))
	for i := 0; i < len(expr); {
		if quote := expr[i]; quote == '\'' || quote == '"' {
			end := expressionQuoteEnd(expr, i)
			out.WriteString(expr[i:end])
			i = end
			continue
		}
		if expr[i] == '$' && i+1 < len(expr) && expressionIdentStart(expr[i+1]) &&
			(i == 0 || !expressionIdentContinue(expr[i-1])) {
			i++
			for i < len(expr) && expressionIdentContinue(expr[i]) {
				out.WriteByte(expr[i])
				i++
			}
			continue
		}
		out.WriteByte(expr[i])
		i++
	}
	return out.String()
}

func expressionQuoteEnd(expr string, start int) int {
	quote := expr[start]
	width := 1
	if start+2 < len(expr) && expr[start+1] == quote && expr[start+2] == quote {
		width = 3
	}
	for i := start + width; i < len(expr); i++ {
		if expr[i] == '\\' && i+1 < len(expr) {
			i++
			continue
		}
		if expr[i] == quote && (width == 1 || i+2 < len(expr) && expr[i+1] == quote && expr[i+2] == quote) {
			return i + width
		}
	}
	return len(expr)
}

func expressionIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func expressionIdentContinue(c byte) bool {
	return expressionIdentStart(c) || c >= '0' && c <= '9'
}

func bindings(ctx EvalContext) map[string]any {
	ctx = ctx.prepare()
	return map[string]any{
		"json":      ctx.JSON,
		"node":      ctx.Node,
		"now":       ctx.Now.Format(time.RFC3339),
		"env":       ctx.Env,
		"workflow":  ctx.Workflow,
		"execution": ctx.Execution,
		"item":      ctx.Item,
		"itemIndex": int64(ctx.ItemIndex),
		"entity":    ctx.Entity,
		"user":      ctx.User,
		"tenant":    ctx.Tenant,
		"timestamp": ctx.Timestamp,
		"date":      ctx.Date,
		"time":      ctx.Time,
	}
}

// program returns the compiled program for expression. Programs are cached by
// normalised expression string so the same node parameter pays the
// compilation cost once across runs.
func (e *Evaluator) program(expression string) (*compiled, error) {
	expr := NormalizeExpression(expression)
	if expr == "" {
		return nil, fmt.Errorf("empty expression")
	}
	if cached, ok := e.progCache.Load(expr); ok {
		return cached.(*compiled), nil
	}
	// Two goroutines may compile the same expression concurrently; the last
	// store wins and both programs are identical.
	ast, iss := e.env.Compile(expr)
	if iss.Err() != nil {
		return nil, fmt.Errorf("cel compile: %w", iss.Err())
	}
	prg, err := e.env.Program(ast,
		cel.EvalOptions(cel.OptTrackCost),
		cel.CostLimit(1_000_000),
		plogic.NumericEvalOption(),
	)
	if err != nil {
		return nil, fmt.Errorf("cel program: %w", err)
	}
	if e.progCount.Add(1) > maxCachedPrograms {
		e.progCache.Clear()
		e.progCount.Store(1)
	}
	ready := &compiled{program: prg, paths: fieldPaths(ast.NativeRep().Expr())}
	e.progCache.Store(expr, ready)
	return ready, nil
}

// Compile checks that expression parses and only uses declared variables and
// functions, without evaluating it.
func (e *Evaluator) Compile(expression string) error {
	_, err := e.program(expression)
	return err
}

// EvalLenient evaluates a single CEL expression against ctx and returns the
// result as a plain Go value (nil, bool, number, string, map[string]any or
// []any). An expression that reads a field its record does not have is blank
// (nil) and reported instead of failing. Everything else an expression can
// get wrong (an unknown variable, a syntax error, a function that fails) is
// an error.
func (e *Evaluator) EvalLenient(expression string, ctx EvalContext) (any, *MissingField, error) {
	ready, err := e.program(expression)
	if err != nil {
		return nil, nil, err
	}
	vars := bindings(ctx)
	out, _, err := ready.program.Eval(vars)
	if err == nil {
		return nativeValue(out), nil, nil
	}
	if key, missing := missingKey(err); missing {
		return nil, &MissingField{Expression: expression, Path: missingFieldPath(ready.paths, key, vars)}, nil
	}
	return nil, nil, fmt.Errorf("cel eval: %w", err)
}

// nativeValue converts a CEL result to the value a node or a JSON encoder
// expects. Values that came from the bindings are returned as they were;
// maps and lists built inside the expression are unpacked, and an optional
// (entity.?phone) is its value, or null when it has none.
func nativeValue(val ref.Val) any {
	if optional, ok := val.(*types.Optional); ok {
		if !optional.HasValue() {
			return nil
		}
		return nativeValue(optional.GetValue())
	}
	switch val.Type() {
	case types.NullType:
		return nil
	case types.TimestampType:
		if t, ok := val.Value().(time.Time); ok {
			return t.UTC().Format(time.RFC3339Nano)
		}
	case types.DurationType:
		if d, ok := val.Value().(time.Duration); ok {
			return d.String()
		}
	case types.BytesType:
		if b, ok := val.Value().([]byte); ok {
			return string(b)
		}
	}
	raw := val.Value()
	switch raw.(type) {
	case nil, bool, string, int64, uint64, float64, map[string]any, []any:
		return raw
	}
	if m, ok := val.(traits.Mapper); ok {
		out := make(map[string]any)
		for it := m.Iterator(); it.HasNext() == types.True; {
			key := it.Next()
			out[FormatValue(nativeValue(key))] = nativeValue(m.Get(key))
		}
		return out
	}
	if l, ok := val.(traits.Lister); ok {
		size, _ := l.Size().Value().(int64)
		out := make([]any, 0, size)
		for i := int64(0); i < size; i++ {
			out = append(out, nativeValue(l.Get(types.Int(i))))
		}
		return out
	}
	return raw
}

// Preview evaluates what the canvas inspector shows for a field: a {{ }}
// template goes through the same resolver as a run, and a bare expression is
// evaluated as written. Either way a field the sample record does not have
// is blank and reported, exactly as a run would record it.
func Preview(expression string, ctx EvalContext) (any, []MissingField, error) {
	trimmed := strings.TrimSpace(expression)
	if strings.Contains(trimmed, "{{") {
		return ResolveTemplate(trimmed, ctx)
	}
	eval, err := DefaultEvaluator()
	if err != nil {
		return nil, nil, err
	}
	result, missing, err := eval.EvalLenient(trimmed, ctx)
	if missing != nil {
		return nil, []MissingField{*missing}, nil
	}
	if err == nil || !undeclaredReference(err) {
		return result, nil, err
	}
	// Studio conditions are bare record fields (amount > 1000). The template
	// environment does not declare those names; the record evaluator does.
	record := previewRecord(ctx)
	if len(record) == 0 {
		return nil, nil, err
	}
	result, err = plogic.EvalRecord(context.Background(), trimmed, record)
	return result, nil, err
}

func undeclaredReference(err error) bool {
	return err != nil && strings.Contains(err.Error(), "undeclared reference")
}

// previewRecord is the object a studio condition evaluates. Trigger previews
// pass it as payload; a flat sample context is the record itself.
func previewRecord(ctx EvalContext) map[string]any {
	if payload, ok := ctx.JSON["payload"].(map[string]any); ok && len(payload) > 0 {
		return payload
	}
	return ctx.JSON
}

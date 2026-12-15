package logic

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const maxRecordCELAttempts = 32

// recordFieldName matches a CEL identifier that can be declared as a variable.
var (
	recordFieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	undeclaredRefRE = regexp.MustCompile(`undeclared reference to '([A-Za-z_][A-Za-z0-9_]*)'`)
	missingFieldRE  = regexp.MustCompile(`no such key: "?([A-Za-z_][A-Za-z0-9_]*)"?`)
)

// recordFieldReserved are identifiers that cannot be redeclared as payload fields.
// Reserved words and CEL type/function names stay available as language constructs;
// those payload keys are still readable as input.<field> and entity.<field>.
var recordFieldReserved = map[string]struct{}{
	"input": {}, "entity": {},
	"as": {}, "break": {}, "const": {}, "continue": {}, "else": {}, "false": {},
	"for": {}, "function": {}, "if": {}, "import": {}, "in": {}, "let": {},
	"loop": {}, "package": {}, "namespace": {}, "null": {}, "return": {},
	"true": {}, "var": {}, "void": {}, "while": {},
	"bool": {}, "bytes": {}, "double": {}, "duration": {}, "dyn": {}, "int": {},
	"list": {}, "map": {}, "null_type": {}, "string": {}, "timestamp": {},
	"type": {}, "uint": {}, "size": {}, "has": {}, "matches": {},
}

// EvalRecord evaluates expression against record.
// record is bound as both input and entity, and each identifier-safe field is
// also bound under its own name so studio expressions such as amount > 1000
// and input.amount > 1000 evaluate against the same object.
func EvalRecord(ctx context.Context, expression string, record map[string]any) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	working, _ := NormalizeJSONNumbers(record).(map[string]any)
	if working == nil {
		working = map[string]any{}
	}
	var prg cel.Program
	for attempt := 0; attempt < maxRecordCELAttempts; attempt++ {
		bindings, opts := recordCELBindings(working)
		if prg == nil {
			next, err := cel.NewEnv(opts...)
			if err != nil {
				err = fmt.Errorf("cel env: %w", err)
				logging.LogInfraFailure(logging.RootContext("logic", "cel"), "logic.cel.env_failed", "logic.EvalRecord", "new_env", err)
				return nil, err
			}
			ast, iss := next.Compile(expression)
			if iss.Err() != nil {
				name, ok := undeclaredField(iss.Err())
				if !ok {
					return nil, fmt.Errorf("cel compile: %w", iss.Err())
				}
				if _, exists := working[name]; exists {
					return nil, fmt.Errorf("cel compile: %w", iss.Err())
				}
				working[name] = ""
				continue
			}
			compiled, err := next.Program(ast, cel.CostLimit(celDefaultCostLimit), cel.InterruptCheckFrequency(celInterruptCheckFrequency), NumericEvalOption())
			if err != nil {
				err = fmt.Errorf("cel program: %w", err)
				logging.LogInfraFailure(logging.RootContext("logic", "cel"), "logic.cel.program_failed", "logic.EvalRecord", "program", err)
				return nil, err
			}
			prg = compiled
		}
		evalCtx, cancel := context.WithTimeout(ctx, celDefaultTimeout)
		out, _, err := prg.ContextEval(evalCtx, bindings)
		cancel()
		if err == nil && out != nil && types.IsError(out) {
			err = fmt.Errorf("%s", out.Value())
		}
		if err == nil {
			return out.Value(), nil
		}
		if name, ok := missingField(err); ok {
			if _, exists := working[name]; !exists {
				working[name] = ""
				prg = nil
				continue
			}
		}
		err = fmt.Errorf("cel eval: %w", err)
		logging.LogInfraFailure(ctx, "logic.cel.eval_failed", "logic.EvalRecord", "context_eval", err)
		return nil, err
	}
	return nil, fmt.Errorf("cel eval: expression referenced too many missing fields")
}

// CompileRecord checks expression the way a studio condition runs: input and
// entity are declared, and bare payload fields such as amount > 1000 are
// accepted even though the record is not known at publish time.
func CompileRecord(expression string) error {
	extra := map[string]struct{}{}
	for attempt := 0; attempt < maxRecordCELAttempts; attempt++ {
		env, err := cel.NewEnv(recordCompileOptions(extra)...)
		if err != nil {
			return fmt.Errorf("cel env: %w", err)
		}
		_, iss := env.Compile(expression)
		if iss.Err() == nil {
			return nil
		}
		name, ok := undeclaredField(iss.Err())
		if !ok {
			return fmt.Errorf("cel compile: %w", iss.Err())
		}
		if _, seen := extra[name]; seen {
			return fmt.Errorf("cel compile: %w", iss.Err())
		}
		extra[name] = struct{}{}
	}
	return fmt.Errorf("cel compile: expression referenced too many unknown fields")
}

func recordCELBindings(record map[string]any) (map[string]any, []cel.EnvOption) {
	bindings := map[string]any{
		"input":  record,
		"entity": record,
	}
	opts := recordCompileOptions(nil)
	names := make([]string, 0, len(record))
	for name := range record {
		if !isRecordFieldName(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		opts = append(opts, cel.Variable(name, cel.DynType))
		bindings[name] = record[name]
	}
	return bindings, opts
}

func recordCompileOptions(extra map[string]struct{}) []cel.EnvOption {
	opts := []cel.EnvOption{
		cel.Variable("input", cel.DynType),
		cel.Variable("entity", cel.DynType),
		cel.CrossTypeNumericComparisons(true),
	}
	names := make([]string, 0, len(extra))
	for name := range extra {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		opts = append(opts, cel.Variable(name, cel.DynType))
	}
	return opts
}

func isRecordFieldName(name string) bool {
	if !recordFieldName.MatchString(name) {
		return false
	}
	_, reserved := recordFieldReserved[name]
	return !reserved
}

func undeclaredField(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	match := undeclaredRefRE.FindStringSubmatch(err.Error())
	if len(match) != 2 || !isRecordFieldName(match[1]) {
		return "", false
	}
	return match[1], true
}

func missingField(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	match := missingFieldRE.FindStringSubmatch(err.Error())
	if len(match) != 2 || !isRecordFieldName(match[1]) {
		return "", false
	}
	return match[1], true
}

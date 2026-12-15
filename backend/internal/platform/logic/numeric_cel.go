package logic

import (
	"encoding/json"
	"math"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/functions"
	"github.com/google/cel-go/common/operators"
	"github.com/google/cel-go/common/stdlib"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"
	"github.com/google/cel-go/common/types/traits"
	"github.com/google/cel-go/interpreter"
)

// NumericEvalOption lets studio formulas mix JSON numbers (double) with integer
// literals, so amount + 1 and amount * 0.1 > 100 evaluate instead of failing
// with "no such overload" or "no matching overload".
func NumericEvalOption() cel.ProgramOption {
	return cel.CustomDecoratorV2(decorateFlexNumeric)
}

// NormalizeJSONNumbers converts encoding/json numbers into float64 so CEL sees
// the same numeric type the API stored. Nested objects and arrays are copied.
func NormalizeJSONNumbers(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = NormalizeJSONNumbers(item)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = NormalizeJSONNumbers(item)
		}
		return out
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	default:
		return v
	}
}

// flexCall replaces a binary arithmetic or comparison call. It evaluates each
// operand once and then applies either the relaxed numeric rule or the
// operator's standard implementation to the two values. Handing the operands
// back to the replaced call instead would evaluate them a second time, and in
// a chain such as a + b + c + ... every level doubles the work of the one below.
type flexCall struct {
	id       int64
	op       string
	overload string
	lhs      interpreter.InterpretableV2
	rhs      interpreter.InterpretableV2
}

func decorateFlexNumeric(i interpreter.InterpretableV2) (interpreter.InterpretableV2, error) {
	call, ok := i.(interpreter.InterpretableCall)
	if !ok || !flexNumericOp(call.Function()) {
		return i, nil
	}
	args := call.Args()
	if len(args) != 2 {
		return i, nil
	}
	return &flexCall{
		id:       i.ID(),
		op:       call.Function(),
		overload: call.OverloadID(),
		lhs:      args[0],
		rhs:      args[1],
	}, nil
}

func (f *flexCall) ID() int64 { return f.id }

func (f *flexCall) Eval(ctx interpreter.Activation) ref.Val {
	return f.compute(f.lhs.Eval(ctx), f.rhs.Eval(ctx))
}

func (f *flexCall) Exec(frame *interpreter.ExecutionFrame) ref.Val {
	return f.compute(f.lhs.Exec(frame), f.rhs.Exec(frame))
}

// standardBinaryOps is CEL's own implementation of the arithmetic and ordering
// operators, by operator, as its standard library declares them.
var standardBinaryOps = func() map[string]*functions.Overload {
	ops := map[string]*functions.Overload{}
	for _, fn := range stdlib.Functions() {
		if !flexNumericOp(fn.Name()) {
			continue
		}
		bindings, err := fn.Bindings()
		if err != nil {
			continue
		}
		for _, binding := range bindings {
			if binding.Operator == fn.Name() && binding.Binary != nil {
				ops[fn.Name()] = binding
			}
		}
	}
	return ops
}()

// standard applies the operator to its evaluated operands the way the call it
// replaces does (the interpreter's binary, == and != calls): an error or an
// unknown operand is the result, == and != compare any two values, and the
// other operators need the left operand's type to support them.
func (f *flexCall) standard(lhs, rhs ref.Val) ref.Val {
	if types.IsError(lhs) {
		return lhs
	}
	if types.IsError(rhs) {
		return rhs
	}
	var unknown *types.Unknown
	unknown, _ = types.MaybeMergeUnknowns(lhs, unknown)
	unknown, _ = types.MaybeMergeUnknowns(rhs, unknown)
	if unknown != nil {
		return unknown
	}
	switch f.op {
	case operators.Equals:
		return types.Equal(lhs, rhs)
	case operators.NotEquals:
		return types.Bool(types.Equal(lhs, rhs) != types.True)
	}
	if op := standardBinaryOps[f.op]; op != nil && (op.OperandTrait == 0 || lhs.Type().HasTrait(op.OperandTrait)) {
		return types.LabelErrNode(f.id, op.Binary(lhs, rhs))
	}
	if lhs.Type().HasTrait(traits.ReceiverType) {
		return types.LabelErrNode(f.id, lhs.(traits.Receiver).Receive(f.op, f.overload, []ref.Val{rhs}))
	}
	return types.NewErrWithNodeID(f.id, "no such overload: %s", f.op)
}

type numKind int

const (
	numNone numKind = iota
	numInt
	numFloat
)

func (f *flexCall) compute(lhs, rhs ref.Val) ref.Val {
	if types.IsUnknownOrError(lhs) || types.IsUnknownOrError(rhs) {
		return f.standard(lhs, rhs)
	}
	lBlank := celBlank(lhs)
	rBlank := celBlank(rhs)
	lv, lk := celNum(lhs)
	rv, rk := celNum(rhs)

	switch f.op {
	case operators.Equals:
		if lBlank && rBlank {
			return types.True
		}
		if lk == numFloat || rk == numFloat {
			if lk == numNone || rk == numNone {
				return f.standard(lhs, rhs)
			}
			return types.Bool(lv == rv)
		}
		return f.standard(lhs, rhs)
	case operators.NotEquals:
		if lBlank && rBlank {
			return types.False
		}
		if lk == numFloat || rk == numFloat {
			if lk == numNone || rk == numNone {
				return f.standard(lhs, rhs)
			}
			return types.Bool(lv != rv)
		}
		return f.standard(lhs, rhs)
	default:
		useFloat := lk == numFloat || rk == numFloat || (lBlank && rk != numNone) || (rBlank && lk != numNone)
		if !useFloat {
			return f.standard(lhs, rhs)
		}
		if lBlank {
			lv = 0
		} else if lk == numNone {
			return f.standard(lhs, rhs)
		}
		if rBlank {
			rv = 0
		} else if rk == numNone {
			return f.standard(lhs, rhs)
		}
		return applyFlexOp(f.op, lv, rv)
	}
}

func applyFlexOp(op string, lv, rv float64) ref.Val {
	switch op {
	case operators.Add:
		return types.Double(lv + rv)
	case operators.Subtract:
		return types.Double(lv - rv)
	case operators.Multiply:
		return types.Double(lv * rv)
	case operators.Divide:
		if rv == 0 {
			return types.NewErr("division by zero")
		}
		return types.Double(lv / rv)
	case operators.Modulo:
		if rv == 0 {
			return types.NewErr("modulus by zero")
		}
		return types.Double(math.Mod(lv, rv))
	case operators.Greater:
		return types.Bool(lv > rv)
	case operators.GreaterEquals:
		return types.Bool(lv >= rv)
	case operators.Less:
		return types.Bool(lv < rv)
	case operators.LessEquals:
		return types.Bool(lv <= rv)
	default:
		return types.NewErr("unsupported numeric operator")
	}
}

func flexNumericOp(op string) bool {
	switch op {
	case operators.Add, operators.Subtract, operators.Multiply, operators.Divide, operators.Modulo,
		operators.Greater, operators.GreaterEquals, operators.Less, operators.LessEquals,
		operators.Equals, operators.NotEquals:
		return true
	default:
		return false
	}
}

func celNum(v ref.Val) (float64, numKind) {
	switch n := v.(type) {
	case types.Double:
		return float64(n), numFloat
	case types.Int:
		return float64(int64(n)), numInt
	case types.Uint:
		return float64(uint64(n)), numInt
	default:
		return 0, numNone
	}
}

// celBlank is a missing or empty studio field. Templates already render those
// as empty text; numeric comparisons treat them as zero, and == "" is true.
func celBlank(v ref.Val) bool {
	if v == nil || v == types.NullValue {
		return true
	}
	s, ok := v.(types.String)
	return ok && string(s) == ""
}

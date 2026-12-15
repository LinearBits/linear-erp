package logic_test

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/cel-go/cel"

	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

func TestCEL_Eval(t *testing.T) {
	c, err := logic.NewCEL()
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Eval("input.quantity >= 10", map[string]any{"input": map[string]any{"quantity": 12}})
	if err != nil {
		t.Fatal(err)
	}
	if out != true {
		t.Fatalf("expected true, got %v", out)
	}
	sum, err := c.Eval("input.amount + 1", map[string]any{"input": map[string]any{"amount": json.Number("10")}})
	if err != nil {
		t.Fatal(err)
	}
	if !nearFloat(sum, 11) {
		t.Fatalf("input.amount + 1 = %#v", sum)
	}
}

func TestEvalRecord_BareFieldAndInput(t *testing.T) {
	record := map[string]any{"amount": 1500.0, "status": "approved"}
	out, err := logic.EvalRecord(t.Context(), "amount > 1000 && input.amount > 1000 && entity.status == 'approved'", record)
	if err != nil {
		t.Fatal(err)
	}
	if out != true {
		t.Fatalf("expected true, got %v", out)
	}
}

func TestEvalRecord_SkipsReservedFieldNames(t *testing.T) {
	record := map[string]any{"in": "kept", "amount": 5.0}
	out, err := logic.EvalRecord(t.Context(), `amount == 5.0 && input["in"] == "kept"`, record)
	if err != nil {
		t.Fatal(err)
	}
	if out != true {
		t.Fatalf("expected true, got %v", out)
	}
}

func TestEvalRecord_MixedNumericAndMissingFields(t *testing.T) {
	record := map[string]any{"amount": json.Number("1500"), "status": "approved", "phone": nil}
	ctx := t.Context()

	sum, err := logic.EvalRecord(ctx, "amount + 1", record)
	if err != nil {
		t.Fatal(err)
	}
	if !nearFloat(sum, 1501) {
		t.Fatalf("amount + 1 = %#v", sum)
	}
	scaled, err := logic.EvalRecord(ctx, "amount * 0.1 > 100", record)
	if err != nil {
		t.Fatal(err)
	}
	if scaled != true {
		t.Fatalf("scaled compare = %#v", scaled)
	}
	same, err := logic.EvalRecord(ctx, "amount == 1500", record)
	if err != nil || same != true {
		t.Fatalf("amount == 1500: %#v %v", same, err)
	}
	emptyPhone, err := logic.EvalRecord(ctx, "entity.phone == ''", record)
	if err != nil || emptyPhone != true {
		t.Fatalf("nil phone: %#v %v", emptyPhone, err)
	}
	missing, err := logic.EvalRecord(ctx, "entity.notes == '' && entity.amount > 1000", record)
	if err != nil || missing != true {
		t.Fatalf("missing notes: %#v %v", missing, err)
	}
	small, err := logic.EvalRecord(ctx, "entity.missing_amount < 1000", map[string]any{"status": "open"})
	if err != nil || small != true {
		t.Fatalf("missing amount compares as zero: %#v %v", small, err)
	}
	kept, err := logic.EvalRecord(ctx, "'status' in entity && size(input) == 1", map[string]any{"status": "open"})
	if err != nil || kept != true {
		t.Fatalf("map operators: %#v %v", kept, err)
	}
}

// A chain of one operator evaluates each operand once: 64 terms cost 64
// evaluations. Evaluating the operands again at every level made it 2^64.
func TestEvalRecord_LongOperatorChainEvaluatesEachOperandOnce(t *testing.T) {
	record := map[string]any{"amount": json.Number("2"), "name": "ab"}
	const terms = 64
	cases := []struct {
		name string
		term string
		want any
	}{
		{"text", "name", strings.Repeat("ab", terms)},
		{"whole numbers", "1", int64(terms)},
		{"record numbers", "amount", float64(2 * terms)},
		{"mixed numbers", "amount + 1", float64(3 * terms)},
	}
	for _, tc := range cases {
		expression := strings.TrimSuffix(strings.Repeat(tc.term+" + ", terms), " + ")
		type result struct {
			out any
			err error
		}
		done := make(chan result, 1)
		go func() {
			out, err := logic.EvalRecord(context.Background(), expression, record)
			done <- result{out, err}
		}()
		select {
		case got := <-done:
			if got.err != nil || got.out != tc.want {
				t.Errorf("%s: %d terms = %#v, %v; want %#v", tc.name, terms, got.out, got.err, tc.want)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("%s: a chain of %d terms did not finish", tc.name, terms)
		}
	}
}

// Where the relaxed numeric rule does not apply, an operator gives exactly
// what CEL gives without the option: the same value or the same error.
func TestNumericEvalOption_KeepsStandardOperatorResults(t *testing.T) {
	env, err := cel.NewEnv(cel.Variable("input", cel.DynType), cel.CrossTypeNumericComparisons(true))
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"i": int64(7), "j": int64(2), "zero": int64(0), "s": "ab", "l": []any{"x"}, "m": map[string]any{"k": "v"}, "t": true}
	eval := func(expression string, opts ...cel.ProgramOption) string {
		ast, iss := env.Compile(expression)
		if iss.Err() != nil {
			t.Fatalf("%s: %v", expression, iss.Err())
		}
		prg, err := env.Program(ast, opts...)
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		out, _, err := prg.Eval(map[string]any{"input": input})
		if err != nil {
			return "error: " + err.Error()
		}
		raw, _ := json.Marshal(out.Value())
		return string(raw)
	}
	for _, expression := range []string{
		`input.i + input.j`, `input.i - input.j`, `input.i * input.j`, `input.i / input.j`, `input.i % input.j`,
		`input.i / input.zero`, `input.i % input.zero`, `input.i > input.j`, `input.i <= input.j`, `input.i == input.j`, `input.i != input.j`,
		`input.s + input.s`, `input.s < input.s + "c"`, `input.s >= "b"`, `input.s == "ab"`, `input.s != input.i`,
		`input.s - input.s`, `input.s * input.j`, `input.s + input.i`, `input.i + input.s`, `input.s > input.i`,
		`input.l + input.l`, `input.l == ["x"]`, `input.l - input.l`, `input.m == {"k": "v"}`, `input.m + input.m`, `input.m < input.m`,
		`input.t == true`, `input.t != input.s`, `input.t < false`, `input.t + input.t`,
		`timestamp("2026-01-02T00:00:00Z") - duration("24h") == timestamp("2026-01-01T00:00:00Z")`,
		`duration("1h") + duration("30m") > duration("1h")`, `timestamp("2026-01-02T00:00:00Z") - timestamp("2026-01-01T00:00:00Z")`,
		`b"a" + b"b" == b"ab"`, `2u * 3u + 1u`, `2u - 3u`, `(input.i / input.zero) + input.j`, `input.j + (input.i % input.zero)`,
		`input.missing + input.i`, `[1, 2, 3].map(x, x * input.i + input.j)`,
	} {
		if standard, relaxed := eval(expression), eval(expression, logic.NumericEvalOption()); relaxed != standard {
			t.Errorf("%s = %s with the option, %s without", expression, relaxed, standard)
		}
	}
}

func TestCompileRecord_BareField(t *testing.T) {
	if err := logic.CompileRecord("amount > 1000 && amount * 0.1 > 100"); err != nil {
		t.Fatal(err)
	}
	if err := logic.CompileRecord("input.quantity > 0"); err != nil {
		t.Fatal(err)
	}
	if err := logic.CompileRecord("not valid cel @@"); err == nil {
		t.Fatal("expected syntax error")
	}
}

func nearFloat(v any, want float64) bool {
	f, ok := v.(float64)
	return ok && math.Abs(f-want) < 1e-9
}

func TestValidateJSONSchema(t *testing.T) {
	schema := []byte(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`)
	valid := []byte(`{"name":"test"}`)
	if err := logic.ValidateJSONSchema(schema, valid); err != nil {
		t.Fatal(err)
	}
	invalid := []byte(`{}`)
	if err := logic.ValidateJSONSchema(schema, invalid); err == nil {
		t.Fatal("expected validation error")
	}
}

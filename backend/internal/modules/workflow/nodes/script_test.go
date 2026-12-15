package nodes

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

// scriptedExecutor is a CodeExecutor that records its call and answers with a
// fixed value or error.
type scriptedExecutor struct {
	value     any
	err       error
	script    string
	input     any
	timeoutMs int
}

func (e *scriptedExecutor) RunWithTimeoutMs(_ context.Context, script string, input any, timeoutMs int) (any, error) {
	e.script, e.input, e.timeoutMs = script, input, timeoutMs
	return e.value, e.err
}

func TestRunScript(t *testing.T) {
	executor := &scriptedExecutor{value: map[string]any{"ids": []string{"a"}, "n": int64(2)}}
	nc := NodeContext{Inputs: map[string]any{"timeout": "250"}, Env: Env{JS: executor}}
	value, failed := RunScript(nc, "test-node", "return 1", map[string]any{"x": 1.0})
	if failed != nil {
		t.Fatalf("RunScript failed: %+v", failed)
	}
	if want := map[string]any{"ids": []any{"a"}, "n": 2.0}; !reflect.DeepEqual(value, want) {
		t.Fatalf("value = %#v, want the plain JSON %#v", value, want)
	}
	if executor.script != "return 1" || executor.timeoutMs != 250 || !reflect.DeepEqual(executor.input, map[string]any{"x": 1.0}) {
		t.Fatalf("executor received %q, %#v, %d", executor.script, executor.input, executor.timeoutMs)
	}

	RunScript(NodeContext{Env: Env{JS: executor}}, "test-node", "x", nil)
	if executor.timeoutMs != DefaultScriptTimeoutMs {
		t.Fatalf("default timeout = %d, want %d", executor.timeoutMs, DefaultScriptTimeoutMs)
	}
}

func TestRunScriptFailsTheNode(t *testing.T) {
	throwing := &scriptedExecutor{err: errors.New("boom")}
	_, failed := RunScript(NodeContext{Env: Env{JS: throwing}}, "test-node", "x", nil)
	if failed == nil || failed.Error != "Script failed: boom" || failed.Outputs["error"] != "boom" {
		t.Fatalf("a throwing script: %+v", failed)
	}
	if _, hasResult := failed.Outputs["result"]; hasResult {
		t.Fatal("a failed script must not produce a result")
	}

	_, failed = RunScript(NodeContext{Env: Env{}}, "test-node", "x", nil)
	if failed == nil || !strings.Contains(failed.Error, "not configured") {
		t.Fatalf("no executor: %+v", failed)
	}

	working := &scriptedExecutor{value: 1.0}
	for _, timeout := range []any{0, -5, 1.5, "soon", MaxScriptTimeoutMs + 1, 1e300, true} {
		_, failed := RunScript(NodeContext{Inputs: map[string]any{"timeout": timeout}, Env: Env{JS: working}}, "test-node", "x", nil)
		if failed == nil || !strings.Contains(failed.Error, "Invalid timeout") {
			t.Errorf("timeout %#v: %+v, want an invalid-timeout failure", timeout, failed)
		}
	}
	if working.script != "" {
		t.Fatal("the script ran although its timeout was invalid")
	}
}

// The platform stops every script after scripting.MaxSandboxTimeout, however
// long a step's own timeout is. A script cut there must be told so: a bare
// "timed out" under a 30 second timeout reads as a script that ran 30 seconds.
func TestScriptTimeoutNamesTheLimitThatApplied(t *testing.T) {
	const endless = "while (true) {}"
	env := Env{JS: scripting.NewJSExecutor()}
	platformLimit := strconv.FormatInt(scripting.MaxSandboxTimeout.Milliseconds(), 10) + " ms"

	_, failed := RunScript(NodeContext{Ctx: context.Background(), Inputs: map[string]any{"timeout": 30_000}, Env: env}, "test-node", endless, nil)
	if failed == nil || !strings.Contains(failed.Error, "timed out") || !strings.Contains(failed.Error, platformLimit) || !strings.Contains(failed.Error, "30000 ms") {
		t.Fatalf("a script cut by the platform limit: %+v, want the %s limit and the step's 30000 ms named", failed, platformLimit)
	}
	if failed.Outputs["error"] != strings.TrimPrefix(failed.Error, "Script failed: ") {
		t.Fatalf("the error output %q must carry the same message as the node error %q", failed.Outputs["error"], failed.Error)
	}

	// A script that used up the step's own, shorter timeout was not cut by the
	// platform limit, and is not told that it was.
	_, failed = RunScript(NodeContext{Ctx: context.Background(), Inputs: map[string]any{"timeout": 20}, Env: env}, "test-node", endless, nil)
	if failed == nil || !strings.Contains(failed.Error, "timed out") || strings.Contains(failed.Error, platformLimit) {
		t.Fatalf("a script cut by the step's own timeout: %+v", failed)
	}
}

package scripting

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// actAsRunnerEnv makes this test binary act as the script-runner child: the
// runner wrapper below starts it with this variable set.
const actAsRunnerEnv = "SCRIPTING_TEST_ACT_AS_RUNNER"

func TestMain(m *testing.M) {
	if os.Getenv(actAsRunnerEnv) == "1" {
		os.Exit(RunnerMain())
	}
	os.Exit(m.Run())
}

// useTestRunner points SCRIPT_RUNNER_PATH at a wrapper that runs this test
// binary as the script-runner (the child gets no environment of its own).
func useTestRunner(t *testing.T) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), "script-runner")
	body := "#!/bin/sh\n" + actAsRunnerEnv + "=1 exec '" + self + "' -test.run='^$'\n"
	if err := os.WriteFile(wrapper, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(RunnerPathEnv, wrapper)
}

func TestIsolatedRun_ReturnsResultAndContextVariables(t *testing.T) {
	useTestRunner(t)
	exec := NewJSExecutor()
	exec.Timeout = 5 * time.Second

	out, err := exec.Run(context.Background(), "return json.a * 2", map[string]any{"a": 21})
	if err != nil {
		t.Fatal(err)
	}
	if out != float64(42) {
		t.Fatalf("result = %#v, want 42", out)
	}

	ctx := context.WithValue(context.Background(), ContextVariablesKey, map[string]any{"name": "Ada"})
	out, err = exec.Run(ctx, "return {greeting: 'hi ' + context.name, ok: true}", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := out.(map[string]any)
	if got["greeting"] != "hi Ada" || got["ok"] != true {
		t.Fatalf("result = %#v", out)
	}
}

func TestIsolatedRun_ScriptErrorReachesCaller(t *testing.T) {
	useTestRunner(t)
	exec := NewJSExecutor()
	exec.Timeout = 5 * time.Second
	_, err := exec.Run(context.Background(), "throw new Error('boom')", nil)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the script's error", err)
	}
}

// A native built-in allocates without returning to the VM, so no in-VM limit
// stops it: the child ends on its heap limit (ErrMemoryLimit) or, for a native
// loop slower than its allocations, is killed at the deadline (ErrTimeout).
// Either way the caller gets an error promptly. Both scripts would take
// gigabytes if allowed to finish.
func TestIsolatedRun_NativeAllocationEndsTheChildNotTheCaller(t *testing.T) {
	useTestRunner(t)
	for name, script := range map[string]string{
		"string repeat": "return 'a'.repeat(1e9).length",
		"sparse spread": "var a = []; a.length = 2e8; return [...a].length",
	} {
		t.Run(name, func(t *testing.T) {
			exec := NewJSExecutor()
			exec.Timeout = 2 * time.Second
			exec.MemoryLimitBytes = 64 << 20
			start := time.Now()
			_, err := exec.Run(context.Background(), script, nil)
			if !errors.Is(err, ErrMemoryLimit) && !errors.Is(err, ErrTimeout) {
				t.Fatalf("err = %v, want ErrMemoryLimit or ErrTimeout", err)
			}
			if elapsed := time.Since(start); elapsed > 8*time.Second {
				t.Fatalf("the caller waited %s", elapsed)
			}
		})
	}
}

func TestIsolatedRun_Timeout(t *testing.T) {
	useTestRunner(t)
	exec := NewJSExecutor()
	exec.Timeout = 300 * time.Millisecond
	start := time.Now()
	_, err := exec.Run(context.Background(), "while (true) {}", nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("timeout took %s", elapsed)
	}
}

// Staging and production never run a script in the API process.
func TestRunRefusesWithoutRunnerInProduction(t *testing.T) {
	t.Setenv(RunnerPathEnv, "")
	t.Setenv("APP_ENV", "production")
	_, err := NewJSExecutor().Run(context.Background(), "return 1", nil)
	if !errors.Is(err, ErrRunnerUnavailable) {
		t.Fatalf("err = %v, want ErrRunnerUnavailable", err)
	}
}

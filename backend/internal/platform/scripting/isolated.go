package scripting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Tenant scripts run in a child process, the script-runner binary, when one is
// installed. goja cannot interrupt a native built-in, and the heap watchdog
// only acts between JavaScript instructions, so one call such as
// 'a'.repeat(4e9), a spread of a sparse array of length 4e9, or JSON.stringify
// of one allocates gigabytes before any in-process limit can react. In a child
// that allocation kills the child, not the API serving every tenant.
const (
	// RunnerPathEnv names the script-runner binary. Unset, the binary named
	// script-runner next to the running executable is used when present.
	RunnerPathEnv = "SCRIPT_RUNNER_PATH"

	runnerBinaryName = "script-runner"

	// runnerStartGrace is the time a child gets beyond the script's own
	// deadline to start, report and exit.
	runnerStartGrace = 2 * time.Second

	// runnerHeapHeadroom is the child's own heap (the runtime, the request,
	// the VM) on top of the script's memory limit.
	runnerHeapHeadroom = 32 << 20

	// runnerHeapPollInterval is how often the child samples its heap; a native
	// allocation loop is stopped within a few of these.
	runnerHeapPollInterval = 2 * time.Millisecond

	// runnerExitMemory is the child's exit code when it exceeded its heap.
	runnerExitMemory = 3

	// runnerMaxResponseBytes bounds the result a child may hand back.
	runnerMaxResponseBytes = 16 << 20

	// runnerMaxRequestBytes bounds what a child reads as its request.
	runnerMaxRequestBytes = 64 << 20

	runnerKindTimeout = "timeout"
	runnerKindMemory  = "memory"
	runnerKindTooBig  = "too_large"
	runnerKindError   = "error"
)

// ErrRunnerUnavailable is returned in staging and production when no
// script-runner binary is installed: scripts are refused rather than run in
// the API process.
var ErrRunnerUnavailable = errors.New("script runner is not installed; scripts cannot run")

// ErrResultTooLarge is returned when a script's result exceeds what a child
// may return.
var ErrResultTooLarge = errors.New("script result is too large")

type runnerRequest struct {
	Script           string         `json:"script"`
	Input            any            `json:"input"`
	Vars             map[string]any `json:"vars,omitempty"`
	HasVars          bool           `json:"has_vars,omitempty"`
	TimeoutMs        int64          `json:"timeout_ms"`
	MemoryLimitBytes uint64         `json:"memory_limit_bytes"`
	MaxScriptBytes   int            `json:"max_script_bytes"`
	CallStackSize    int            `json:"call_stack_size"`
}

type runnerResponse struct {
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

// isolatedRunner returns the script-runner binary to run scripts in, or ""
// to run them in this process (development and tests without the binary).
// Staging and production never fall back to this process.
func isolatedRunner() (string, error) {
	if path := strings.TrimSpace(os.Getenv(RunnerPathEnv)); path != "" {
		return path, nil
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), runnerBinaryName)
		if st, statErr := os.Stat(candidate); statErr == nil && st.Mode().IsRegular() {
			return candidate, nil
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "production", "staging":
		return "", ErrRunnerUnavailable
	}
	return "", nil
}

// runIsolated runs script in a script-runner child and maps its outcome onto
// the errors runInProcess returns.
func (e *JSExecutor) runIsolated(ctx context.Context, runner string, cfg SandboxConfig, script string, jsonInput any) (any, error) {
	start := time.Now()
	timeout := executionTimeout(ctx, cfg.Timeout)
	if timeout <= 0 {
		observeScriptOutcome("timeout", start)
		return nil, ErrTimeout
	}
	req := runnerRequest{
		Script:           script,
		Input:            jsonInput,
		TimeoutMs:        max(timeout.Milliseconds(), 1),
		MemoryLimitBytes: cfg.MemoryLimitBytes,
		MaxScriptBytes:   cfg.MaxScriptBytes,
		CallStackSize:    cfg.CallStackSize,
	}
	if vars, ok := ctx.Value(ContextVariablesKey).(map[string]any); ok {
		req.Vars, req.HasVars = vars, true
	}
	body, err := json.Marshal(req)
	if err != nil {
		observeScriptOutcome("error", start)
		return nil, fmt.Errorf("script input is not JSON: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout+runnerStartGrace)
	defer cancel()
	respRead, respWrite, err := os.Pipe()
	if err != nil {
		observeScriptOutcome("error", start)
		return nil, fmt.Errorf("start script runner: %w", err)
	}
	defer respRead.Close()

	// The child inherits nothing of this process's environment: no database
	// URL, no keys.
	cmd := exec.CommandContext(runCtx, runner)
	cmd.Env = []string{"GOMAXPROCS=2"}
	cmd.Stdin = bytes.NewReader(body)
	cmd.Stdout = io.Discard
	var stderr tailBuffer
	cmd.Stderr = &stderr
	cmd.ExtraFiles = []*os.File{respWrite}
	if err := cmd.Start(); err != nil {
		respWrite.Close()
		observeScriptOutcome("error", start)
		logging.LogInfraFailure(ctx, "scripting.runner.start_failed", "scripting.JSExecutor.runIsolated", "start", err)
		return nil, fmt.Errorf("start script runner: %w", err)
	}
	respWrite.Close()

	type readResult struct {
		data []byte
		err  error
	}
	readDone := make(chan readResult, 1)
	safe.Go(ctx, "erp.scripting.isolated_read", func(context.Context) {
		sent := false
		defer func() {
			if !sent {
				readDone <- readResult{err: errors.New("script runner response reader panicked")}
			}
		}()
		data, err := io.ReadAll(io.LimitReader(respRead, runnerMaxResponseBytes+1))
		// A child still writing past the limit gets a broken pipe and exits,
		// instead of blocking until it is killed at the deadline.
		_ = respRead.Close()
		sent = true
		readDone <- readResult{data, err}
	})
	waitErr := cmd.Wait()
	read := <-readDone

	switch {
	case ctx.Err() != nil:
		observeScriptOutcome("timeout", start)
		return nil, ctx.Err()
	case runCtx.Err() != nil:
		observeScriptOutcome("timeout", start)
		logIsolatedOutcome(ctx, "scripting.execution.timed_out", len(script), start)
		return nil, ErrTimeout
	}
	if len(read.data) > runnerMaxResponseBytes {
		observeScriptOutcome("error", start)
		return nil, ErrResultTooLarge
	}
	if waitErr != nil || read.err != nil || len(read.data) == 0 {
		if childOutOfMemory(waitErr, stderr.String()) {
			observeScriptOutcome("memory", start)
			logIsolatedOutcome(ctx, "scripting.execution.memory_limit_exceeded", len(script), start)
			return nil, ErrMemoryLimit
		}
		observeScriptOutcome("error", start)
		failure := errors.Join(waitErr, read.err)
		if failure == nil {
			failure = errors.New("no response")
		}
		logging.InfraEvent(ctx, slog.LevelError, "scripting.runner.failed",
			logging.ErrorAttr(failure),
			slog.String("stderr_tail", stderr.String()),
			slog.String(logging.FieldFailureLocation, "scripting.JSExecutor.runIsolated"),
		)
		return nil, fmt.Errorf("script runner failed: %w", failure)
	}

	var resp runnerResponse
	if err := json.Unmarshal(read.data, &resp); err != nil {
		observeScriptOutcome("error", start)
		return nil, fmt.Errorf("script runner returned an unreadable result: %w", err)
	}
	switch resp.Kind {
	case "":
		observeScriptOutcome("success", start)
		return resp.Result, nil
	case runnerKindTimeout:
		observeScriptOutcome("timeout", start)
		return nil, ErrTimeout
	case runnerKindMemory:
		observeScriptOutcome("memory", start)
		return nil, ErrMemoryLimit
	case runnerKindTooBig:
		observeScriptOutcome("error", start)
		return nil, ErrScriptTooLarge
	default:
		observeScriptOutcome("error", start)
		return nil, errors.New(resp.Error)
	}
}

func logIsolatedOutcome(ctx context.Context, event string, scriptBytes int, start time.Time) {
	logging.InfraEvent(ctx, slog.LevelWarn, event,
		slog.Int("script_bytes", scriptBytes),
		slog.Duration("duration", time.Since(start)),
		slog.Bool("isolated", true),
		slog.String(logging.FieldFailureLocation, "scripting.JSExecutor.runIsolated"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
	)
}

// childOutOfMemory reports a child that stopped on its heap limit, ran the Go
// runtime out of memory, or was killed by the kernel's OOM killer (SIGKILL
// that this process did not send: it only kills on deadline, handled before).
func childOutOfMemory(waitErr error, stderr string) bool {
	var exitErr *exec.ExitError
	if !errors.As(waitErr, &exitErr) {
		return false
	}
	if exitErr.ExitCode() == runnerExitMemory {
		return true
	}
	if strings.Contains(stderr, "out of memory") {
		return true
	}
	return exitErr.ExitCode() == -1 && strings.Contains(exitErr.String(), "killed")
}

// tailBuffer keeps the last 4 KiB written to it (a child's stderr).
type tailBuffer struct{ buf []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	const keep = 4 << 10
	t.buf = append(t.buf, p...)
	if len(t.buf) > keep {
		t.buf = t.buf[len(t.buf)-keep:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// RunnerMain is the script-runner process: it reads one request on stdin,
// runs the script in this process under the request's limits, and writes the
// outcome to file descriptor 3. It exits with runnerExitMemory as soon as its
// heap passes the script's limit, whatever the script is doing.
func RunnerMain() int {
	respFile := os.NewFile(3, "response")
	if respFile == nil {
		fmt.Fprintln(os.Stderr, "script-runner: file descriptor 3 (response) is not open")
		return 1
	}
	defer respFile.Close()

	var req runnerRequest
	if err := json.NewDecoder(io.LimitReader(os.Stdin, runnerMaxRequestBytes)).Decode(&req); err != nil {
		writeRunnerResponse(respFile, runnerResponse{Kind: runnerKindError, Error: "invalid script request: " + err.Error()})
		return 1
	}
	executor := NewJSExecutor(WithSandboxConfig(SandboxConfig{
		Timeout:          time.Duration(req.TimeoutMs) * time.Millisecond,
		MemoryLimitBytes: req.MemoryLimitBytes,
		MaxScriptBytes:   req.MaxScriptBytes,
		CallStackSize:    req.CallStackSize,
	}))
	cfg := executor.sandboxConfig()
	heapCap := cfg.MemoryLimitBytes + runnerHeapHeadroom
	debug.SetMemoryLimit(int64(heapCap))
	preferAsOOMVictim()
	safe.GoFunc("erp.scripting.heap_cap_exit", func() { exitWhenHeapExceeds(heapCap) })

	if len(req.Script) > cfg.MaxScriptBytes {
		writeRunnerResponse(respFile, runnerResponse{Kind: runnerKindTooBig, Error: ErrScriptTooLarge.Error()})
		return 0
	}
	ctx := context.Background()
	if req.HasVars {
		ctx = context.WithValue(ctx, ContextVariablesKey, req.Vars)
	}
	out, err := executor.runInProcess(ctx, cfg, req.Script, req.Input, func() {})
	resp := runnerResponse{Result: out}
	switch {
	case err == nil:
	case errors.Is(err, ErrTimeout):
		resp = runnerResponse{Kind: runnerKindTimeout, Error: err.Error()}
	case errors.Is(err, ErrMemoryLimit):
		resp = runnerResponse{Kind: runnerKindMemory, Error: err.Error()}
	default:
		resp = runnerResponse{Kind: runnerKindError, Error: err.Error()}
	}
	if !writeRunnerResponse(respFile, resp) {
		return 1
	}
	return 0
}

func writeRunnerResponse(w io.Writer, resp runnerResponse) bool {
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		fmt.Fprintln(os.Stderr, "script-runner: write response:", err)
		return false
	}
	return true
}

// exitWhenHeapExceeds ends the process once its heap passes limit. It reads
// the heap every few milliseconds, also while a native built-in allocates,
// which the in-VM watchdog cannot interrupt.
func exitWhenHeapExceeds(limit uint64) {
	ticker := time.NewTicker(runnerHeapPollInterval)
	defer ticker.Stop()
	var ms runtime.MemStats
	for range ticker.C {
		runtime.ReadMemStats(&ms)
		if ms.HeapAlloc > limit {
			os.Exit(runnerExitMemory)
		}
	}
}

// preferAsOOMVictim makes the kernel's OOM killer pick this child before the
// API should memory run out anyway (Linux only; elsewhere it does nothing).
func preferAsOOMVictim() {
	if runtime.GOOS != "linux" {
		return
	}
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
}

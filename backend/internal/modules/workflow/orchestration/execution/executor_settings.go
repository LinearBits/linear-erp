package execution

import (
	"fmt"
	"strconv"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// Node metadata keys the executor reads. Values are strings.
const (
	metaTimeoutMs       = "timeoutMs"
	metaContinueOnError = "continueOnError"
	metaExecutePerItem  = "executePerItem"
	metaOnItemError     = "onItemError"
	metaInputPort       = "inputPort"
	metaRetries         = "retries"
	metaRetryWaitMs     = "retryWaitMs"
	metaOnError         = "onError"
)

// Values of the onError setting: what a step that still fails after its
// retries does to the run.
const (
	// onErrorStop fails the run (the default).
	onErrorStop = "stop"
	// onErrorPath records the failure and continues the run on the step's
	// error exit (ErrorPort); its other exits are not taken.
	onErrorPath = "errorPath"
)

// ErrorPort is the output a step whose onError is errorPath emits when it
// fails, holding {message, code}. The edges that leave it are the error path.
const ErrorPort = "onError"

// Bounds of the retry settings.
const (
	maxNodeRetries      = 5
	defaultRetryWait    = time.Second
	maxRetryWait        = time.Minute
	maxRetryBackoffWait = 30 * time.Second
)

// Values of the onItemError setting.
const (
	onItemErrorContinue = "continue"
	onItemErrorStop     = "stop"
)

// NodeSettings are a node's execution settings, read once from its metadata.
type NodeSettings struct {
	// Timeout is the node's own time budget; zero means the policy default.
	Timeout time.Duration
	// PerItem runs the node once for every element of its "items" input.
	PerItem bool
	// StopOnItemError ends a per-item node at its first failing item instead
	// of running the remaining items and reporting every failure.
	StopOnItemError bool
	// InputPort is the input index recorded on each item's lineage.
	InputPort int
	// Retries is how many more times a failed step is tried before its
	// failure counts; RetryWait the pause before the first retry (zero: one
	// second), doubled for each one after it (up to maxRetryBackoffWait).
	Retries   int
	RetryWait time.Duration
	// ErrorPath sends a step that still fails down its error exit instead of
	// failing the run.
	ErrorPath bool
}

// SettingError reports a metadata value the executor cannot use. Key names
// the metadata entry.
type SettingError struct {
	Key     string
	Message string
}

func (e *SettingError) Error() string { return e.Message }

// ParseNodeSettings reads and validates a node's execution settings. Save
// validation and the executor both call it, so a setting that would be
// refused at run time is already refused when the workflow is saved.
func ParseNodeSettings(metadata map[string]string, policy wftypes.RunPolicy) (NodeSettings, error) {
	settings := NodeSettings{PerItem: metadata[metaExecutePerItem] == "true"}
	if raw := metadata[metaTimeoutMs]; raw != "" {
		ms, err := strconv.Atoi(raw)
		timeout := time.Duration(ms) * time.Millisecond
		if err != nil || !policy.AllowsNodeTimeout(timeout) {
			return settings, &SettingError{Key: metaTimeoutMs, Message: fmt.Sprintf(
				"%s must be a whole number of milliseconds between %d and %d, got %q",
				metaTimeoutMs, policy.MinNodeTimeout.Milliseconds(), policy.MaxNodeTimeout.Milliseconds(), raw,
			)}
		}
		settings.Timeout = timeout
	}
	switch raw := metadata[metaOnItemError]; raw {
	case "", onItemErrorContinue:
	case onItemErrorStop:
		settings.StopOnItemError = true
	default:
		return settings, &SettingError{Key: metaOnItemError, Message: fmt.Sprintf(
			"%s must be %q or %q, got %q", metaOnItemError, onItemErrorContinue, onItemErrorStop, raw,
		)}
	}
	if raw := metadata[metaInputPort]; raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 0 {
			return settings, &SettingError{Key: metaInputPort, Message: fmt.Sprintf(
				"%s must be a non-negative whole number, got %q", metaInputPort, raw,
			)}
		}
		settings.InputPort = port
	}
	if raw := metadata[metaRetries]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > maxNodeRetries {
			return settings, &SettingError{Key: metaRetries, Message: fmt.Sprintf(
				"%s must be a whole number between 0 and %d, got %q", metaRetries, maxNodeRetries, raw,
			)}
		}
		settings.Retries = n
	}
	if raw := metadata[metaRetryWaitMs]; raw != "" {
		ms, err := strconv.Atoi(raw)
		wait := time.Duration(ms) * time.Millisecond
		if err != nil || wait < 0 || wait > maxRetryWait {
			return settings, &SettingError{Key: metaRetryWaitMs, Message: fmt.Sprintf(
				"%s must be a whole number of milliseconds between 0 and %d, got %q",
				metaRetryWaitMs, maxRetryWait.Milliseconds(), raw,
			)}
		}
		settings.RetryWait = wait
	}
	switch raw := metadata[metaOnError]; raw {
	case "", onErrorStop:
	case onErrorPath:
		settings.ErrorPath = true
	default:
		return settings, &SettingError{Key: metaOnError, Message: fmt.Sprintf(
			"%s must be %q or %q, got %q", metaOnError, onErrorStop, onErrorPath, raw,
		)}
	}
	return settings, nil
}

// retryWait is the pause before retry number n (1-based) of a step.
func (s NodeSettings) retryWait(n int) time.Duration {
	first := s.RetryWait
	if first <= 0 {
		first = defaultRetryWait
	}
	wait := first
	for i := 1; i < n && wait < maxRetryBackoffWait; i++ {
		wait *= 2
	}
	return min(wait, max(first, maxRetryBackoffWait))
}

// retryable reports whether a failure may go away on its own: the node ran
// and failed or ran out of time. A setting, an input, a credential or the
// run's own end fails the same way every time.
func retryable(code string) bool {
	switch code {
	case wftypes.NodeErrFailed, wftypes.NodeErrTimeout, wftypes.NodeErrItemsFailed:
		return true
	}
	return false
}

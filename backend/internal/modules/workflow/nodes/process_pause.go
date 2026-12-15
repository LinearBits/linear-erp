package nodes

import "time"

// A wait step pauses a durable process run by returning the outputs below
// instead of its result. The wait node writes them and the process runner
// reads them; they are defined once so the two cannot drift apart.
const (
	// ProcessPauseOutput is true when the node asks the run to pause.
	ProcessPauseOutput = "__process_pause__"
	// ProcessPauseSignalOutput names the signal that resumes the run.
	ProcessPauseSignalOutput = "signal_name"
	// ProcessPauseContextOutput is the context the node holds until the
	// signal arrives.
	ProcessPauseContextOutput = "context"
	// ProcessPauseTimeoutOutput is how long the run may wait for the signal,
	// in milliseconds. A pause without it waits without limit.
	ProcessPauseTimeoutOutput = "timeout_ms"
)

// MaxProcessWait is the longest wait a wait step may ask for.
const MaxProcessWait = 365 * 24 * time.Hour

// ValidProcessWaitMs reports whether ms is a wait a step may ask for: at
// least one millisecond, so that it is a real deadline and not "no limit",
// and at most MaxProcessWait.
func ValidProcessWaitMs(ms float64) bool {
	return ms >= 1 && ms <= float64(MaxProcessWait.Milliseconds())
}

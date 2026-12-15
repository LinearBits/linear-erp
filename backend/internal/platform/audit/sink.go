package audit

// WorkSink accepts prepared audit work items for asynchronous persistence.
// It lets the audit writer depend on submission semantics instead of a concrete
// worker-pool implementation.
type WorkSink interface {
	Submit(item WorkItem) bool
	Stats() Stats
}

type noopWorkSink struct{}

func (noopWorkSink) Submit(WorkItem) bool { return true }
func (noopWorkSink) Stats() Stats         { return Stats{} }

package orchestration

// ReplaceQueueForTest swaps the internal job channel (tests only).
func (w *ProcessRunWorker) ReplaceQueueForTest(queueSize int) {
	if queueSize <= 0 {
		queueSize = 1
	}
	w.jobs = make(chan ProcessRunJob, queueSize)
	w.workers = 0
}

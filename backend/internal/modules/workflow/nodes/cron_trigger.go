package nodes

// CronTriggerData is set on Env.CronTrigger when the scheduler starts a run.
// It is stored with the run so a retry replays the same tick.
type CronTriggerData struct {
	// ScheduledAt is the tick the run was started for, RFC 3339 in Timezone.
	ScheduledAt string
	// Expression is the cron expression that produced the tick.
	Expression string
	// Timezone is the IANA zone the expression was evaluated in.
	Timezone string
}

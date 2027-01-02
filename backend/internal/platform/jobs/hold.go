package jobs

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// dailyJobs are the jobs RunDailyAt runs, the ones an operator can hold back.
var dailyJobs = []string{
	"attachments-purge",
	"depreciation-run",
	"exchange-rates",
	"pos-reconciliation",
	"recurring-journals",
	"reorder-drafts",
	"revenue-recognition",
	"staff-date-reminders",
	"subscription-renewals",
	"workspace-erasure",
}

var heldJobs struct {
	sync.RWMutex
	keys []string
}

// Hold keeps the daily jobs named from starting by themselves until the server
// starts without them on the list. An operator can still start one by hand
// (RunNow). It refuses a name it does not know: a hold that is misspelled would
// let the job run.
func Hold(jobKeys []string) error {
	for _, key := range jobKeys {
		if !slices.Contains(dailyJobs, key) {
			return fmt.Errorf("JOBS_ON_HOLD: %q is not a nightly job; the nightly jobs are %s", key, strings.Join(dailyJobs, ", "))
		}
	}
	heldJobs.Lock()
	heldJobs.keys = slices.Clone(jobKeys)
	heldJobs.Unlock()
	return nil
}

// OnHold reports a job that waits for an operator to start it.
func OnHold(jobKey string) bool {
	heldJobs.RLock()
	defer heldJobs.RUnlock()
	return slices.Contains(heldJobs.keys, jobKey)
}

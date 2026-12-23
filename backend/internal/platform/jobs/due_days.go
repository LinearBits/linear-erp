package jobs

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
)

// dueDayPassed reports whether the day a document is due (companyday.OfDocument)
// is before the company's today. An invoice due today is not
// overdue until the day is over where the company is.
func dueDayPassed(due, now time.Time, loc *time.Location) bool {
	return companyday.OfDocument(due, loc).Before(companyday.Date(now, loc))
}

// taskPastDue reports whether a task's due time has passed. A due value with no
// time of day (midnight, in UTC or in the company's zone) names a day: the task
// is overdue once that day is over for the company. Any other value is an instant.
func taskPastDue(due, now time.Time, loc *time.Location) bool {
	if loc == nil {
		loc = time.UTC
	}
	atMidnight := func(t time.Time) bool {
		h, m, sec := t.Clock()
		return h == 0 && m == 0 && sec == 0
	}
	if atMidnight(due.UTC()) || atMidnight(due.In(loc)) {
		return dueDayPassed(due, now, loc)
	}
	return due.Before(now)
}

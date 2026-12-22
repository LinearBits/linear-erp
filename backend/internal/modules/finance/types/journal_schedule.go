package types

import "time"

// SetJournalRecurrenceRequest repeats a journal (setJournalRecurrence): copies
// of it are written from NextDate on, monthly, quarterly or yearly.
type SetJournalRecurrenceRequest struct {
	JournalID string `json:"journal_id"`
	Frequency string `json:"frequency"`
	// NextDate (YYYY-MM-DD) is the first copy's date, after the journal's own.
	NextDate string `json:"next_date"`
	// EndDate is the last day a copy may fall on; blank repeats until stopped.
	EndDate string `json:"end_date,omitempty"`
	// AutoPost posts each copy once the journal itself is posted. Otherwise
	// copies wait as drafts.
	AutoPost bool `json:"auto_post,omitempty"`
	// LastAmount is what the last copy posts instead of the journal's amount,
	// when a total spread over the copies does not divide evenly.
	LastAmount float64 `json:"last_amount,omitempty"`
}

// StopJournalRecurrenceRequest stops a journal repeating (stopJournalRecurrence).
type StopJournalRecurrenceRequest struct {
	JournalID string `json:"journal_id"`
}

// SetJournalReversalDateRequest sets the day a manual journal reverses itself
// (setJournalReversalDate).
type SetJournalReversalDateRequest struct {
	JournalID string `json:"journal_id"`
	// ReverseOn (YYYY-MM-DD) is after the journal's date; blank cancels it.
	ReverseOn string `json:"reverse_on"`
}

// JournalSchedule is a journal with its repeat and its own reversal day.
type JournalSchedule struct {
	JournalID, JournalNumber, Description, Status string
	JournalDate                                   time.Time
	Amount                                        float64
	Entries                                       []byte
	// SystemPosting is a journal posted by its source document.
	SystemPosting bool
	// SourceID is the journal this one is a copy of.
	SourceID string

	Recurring         bool
	Frequency         string
	NextDate, EndDate *time.Time
	AutoPost          bool
	LastAmount        float64
	// Anchor is the day of the month the repeat keeps to, 31 for month ends.
	Anchor      int
	LastWritten *time.Time

	AutoReverseOn *time.Time
	// Problem is why the daily job could not post or reverse the journal.
	Problem string
}

// ScheduledJournal is a journal the daily job has to act on: Day is the date
// it posts or reverses on, Timezone its company's.
type ScheduledJournal struct {
	JournalID, TenantID, CompanyID, Timezone string
	Day                                      time.Time
}

// JournalScheduleView is a journal of the schedules list. Days are YYYY-MM-DD.
type JournalScheduleView struct {
	JournalID     string  `json:"journal_id"`
	JournalNumber string  `json:"journal_number,omitempty"`
	Description   string  `json:"description,omitempty"`
	Status        string  `json:"status"`
	JournalDate   string  `json:"journal_date"`
	Amount        float64 `json:"amount"`
	// SourceID is the repeating journal a copy came from.
	SourceID string `json:"source_id,omitempty"`

	Frequency string `json:"frequency,omitempty"`
	NextDate  string `json:"next_date,omitempty"`
	EndDate   string `json:"end_date,omitempty"`
	// Upcoming are the next copies' dates, at most three.
	Upcoming []string `json:"upcoming,omitempty"`
	// Finished is a repeat past its end date.
	Finished    bool    `json:"finished,omitempty"`
	AutoPost    bool    `json:"auto_post,omitempty"`
	LastAmount  float64 `json:"last_amount,omitempty"`
	LastWritten string  `json:"last_written,omitempty"`

	ReverseOn string `json:"reverse_on,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

// JournalSchedules is what a company's journals will do by themselves
// (getJournalSchedules).
type JournalSchedules struct {
	// Today is the company's calendar day.
	Today     string                `json:"today"`
	Repeating []JournalScheduleView `json:"repeating"`
	// Unposted are the copies still to be posted, or waiting for approval.
	Unposted  []JournalScheduleView `json:"unposted"`
	Reversals []JournalScheduleView `json:"reversals"`
	// Truncated is set when a list holds more than it returns.
	Truncated bool `json:"truncated,omitempty"`
}

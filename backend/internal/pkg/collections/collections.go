// Package collections ranks the customers to chase for payment from what they
// still owe, and says how far each one's reminders have come.
package collections

import (
	"math"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
)

// Collection stages: how far a customer's oldest unpaid invoice is past due.
const (
	StageCurrent      = "current"       // nothing past due
	StageGrace        = "grace"         // past due, before the first reminder is due
	StageReminder     = "reminder"      // a friendly reminder
	StageSecondNotice = "second_notice" // still unpaid: a firmer notice
	StageFinalNotice  = "final_notice"  // a last notice before action
	StageEscalate     = "escalate"      // hold the account, hand it over
)

// Stages lists the stages, mildest first.
var Stages = []string{StageCurrent, StageGrace, StageReminder, StageSecondNotice, StageFinalNotice, StageEscalate}

// NoticeStages lists the stages a customer is written to at, mildest first.
var NoticeStages = []string{StageReminder, StageSecondNotice, StageFinalNotice}

// Policy is the number of days past due at which each stage starts.
type Policy struct {
	ReminderDays     int `json:"reminder_days"`
	SecondNoticeDays int `json:"second_notice_days"`
	FinalNoticeDays  int `json:"final_notice_days"`
	EscalateDays     int `json:"escalate_days"`
}

// DefaultPolicy reminds the day after an invoice falls due, sends a
// second notice after two weeks, a final one after 45 days, and escalates at
// 90.
func DefaultPolicy() Policy {
	return Policy{ReminderDays: 1, SecondNoticeDays: 15, FinalNoticeDays: 45, EscalateDays: 90}
}

// Valid reports whether each stage starts from day 1 to 365 and later than the
// one before it.
func (p Policy) Valid() bool {
	last := 0
	for _, days := range []int{p.ReminderDays, p.SecondNoticeDays, p.FinalNoticeDays, p.EscalateDays} {
		if days <= last || days > 365 {
			return false
		}
		last = days
	}
	return true
}

// Stage is the stage of an account whose oldest invoice is daysOverdue past due.
func (p Policy) Stage(daysOverdue int) string {
	switch {
	case daysOverdue >= p.EscalateDays:
		return StageEscalate
	case daysOverdue >= p.FinalNoticeDays:
		return StageFinalNotice
	case daysOverdue >= p.SecondNoticeDays:
		return StageSecondNotice
	case daysOverdue >= p.ReminderDays:
		return StageReminder
	case daysOverdue >= 1:
		// Overdue, under a policy that waits before it reminds.
		return StageGrace
	default:
		return StageCurrent
	}
}

// Doc is one open receivable: what is still owed in base currency
// (negative for a credit note or an unapplied payment) and the day it falls
// due. Days are midnight UTC of the company's calendar date; a zero Due takes
// the document's Date.
type Doc struct {
	ID      string
	Number  string
	PartyID string
	Date    time.Time
	Due     time.Time
	Amount  float64
}

// NewDoc is an open item as a Doc, on the company's calendar (loc). An item with
// no date at all is due today.
func NewDoc(id, number, partyID string, date, due time.Time, amount float64, loc *time.Location, today time.Time) Doc {
	doc := Doc{ID: id, Number: number, PartyID: partyID, Amount: amount}
	if !date.IsZero() {
		doc.Date = companyday.OfDocument(date, loc)
	}
	if !due.IsZero() {
		doc.Due = companyday.OfDocument(due, loc)
	}
	if doc.Date.IsZero() && doc.Due.IsZero() {
		doc.Date = today
	}
	return doc
}

// OverdueDoc is an invoice past its due day with what is still to collect on it.
type OverdueDoc struct {
	ID          string  `json:"id"`
	Number      string  `json:"number"`
	Due         string  `json:"due"`
	DaysOverdue int     `json:"days_overdue"`
	Amount      float64 `json:"amount"`
}

// Account is one customer's position.
type Account struct {
	PartyID string `json:"party_id"`
	// Outstanding is everything owed less the credits; Overdue the part of it
	// past due and NotYetDue the rest.
	Outstanding float64 `json:"outstanding"`
	Overdue     float64 `json:"overdue"`
	NotYetDue   float64 `json:"not_yet_due"`
	// Credits are the credit notes and unapplied payments taken off the
	// oldest invoices.
	Credits float64 `json:"credits"`
	// OldestDue is the due day of the oldest invoice still to collect and
	// DaysOverdue how far past it today is.
	OldestDue   string `json:"oldest_due"`
	DaysOverdue int    `json:"days_overdue"`
	OverdueDocs int    `json:"overdue_docs"`
	OpenDocs    int    `json:"open_docs"`
	Stage       string `json:"stage"`
	// Weight is the overdue money times the days it has been overdue: what
	// orders the worklist.
	Weight float64 `json:"weight"`
	// Invoices are the overdue invoices, oldest first, cut to the worklist's
	// per-account limit.
	Invoices []OverdueDoc `json:"invoices"`
}

// StageTotal is one stage's accounts and overdue money.
type StageTotal struct {
	Stage    string  `json:"stage"`
	Accounts int     `json:"accounts"`
	Overdue  float64 `json:"overdue"`
}

// Summary is the receivables at a glance.
type Summary struct {
	Outstanding float64 `json:"outstanding"`
	Overdue     float64 `json:"overdue"`
	// OverdueShare is Overdue over Outstanding, 0 to 100.
	OverdueShare float64 `json:"overdue_share"`
	// Accounts owe something; OverdueAccounts owe something past due.
	Accounts        int `json:"accounts"`
	OverdueAccounts int `json:"overdue_accounts"`
	// AverageDaysOverdue is the days overdue weighted by the money overdue.
	AverageDaysOverdue float64      `json:"average_days_overdue"`
	Stages             []StageTotal `json:"stages"`
}

func collectDay(t time.Time) string { return t.Format("2006-01-02") }

// Build turns the open receivables into a worklist: one account
// per customer with something past due, the account whose overdue money has
// waited longest first (money times days), and a summary of every account.
//
// A customer's credit notes and unapplied payments come off their oldest
// invoices first: an invoice a credit covers is not chased. An invoice counts
// as overdue from the day after its due day. perAccount caps the invoices
// listed on each account (0: all of them). Amounts are rounded to decimals,
// the base currency's minor units.
//
// Invoices that name no customer are one account with an empty PartyID, so
// the money is still counted and chased. Each stands on its own: a credit
// that names nobody cannot be set against anybody's invoice and is left out.
func Build(docs []Doc, today time.Time, policy Policy, perAccount, decimals int) ([]Account, Summary) {
	round := func(v float64) float64 {
		p := math.Pow(10, float64(decimals))
		return math.Round(v*p) / p
	}
	byParty := map[string][]Doc{}
	var parties []string
	for _, d := range docs {
		if d.Amount == 0 || (d.PartyID == "" && d.Amount < 0) {
			continue
		}
		if _, seen := byParty[d.PartyID]; !seen {
			parties = append(parties, d.PartyID)
		}
		if d.Due.IsZero() {
			d.Due = d.Date
		}
		byParty[d.PartyID] = append(byParty[d.PartyID], d)
	}
	sort.Strings(parties)

	stageTotals := map[string]*StageTotal{}
	summary := Summary{Stages: make([]StageTotal, 0, len(Stages))}
	var weightedDays float64
	worklist := make([]Account, 0)
	for _, party := range parties {
		var invoices []Doc
		var credit float64
		for _, d := range byParty[party] {
			if d.Amount < 0 {
				credit -= d.Amount
			} else {
				invoices = append(invoices, d)
			}
		}
		sort.SliceStable(invoices, func(i, j int) bool {
			if !invoices[i].Due.Equal(invoices[j].Due) {
				return invoices[i].Due.Before(invoices[j].Due)
			}
			return invoices[i].ID < invoices[j].ID
		})
		acct := Account{PartyID: party, Stage: StageCurrent, Invoices: []OverdueDoc{}}
		left := credit
		for _, inv := range invoices {
			amount := inv.Amount
			if left > 0 {
				used := math.Min(left, amount)
				// Rounded as they go: a subtraction that should leave nothing
				// can leave a sliver, which would be an invoice still to chase.
				left = round(left - used)
				amount = round(amount - used)
				acct.Credits += used
			}
			if amount <= 0 {
				continue
			}
			acct.OpenDocs++
			acct.Outstanding += amount
			days := int(math.Round(today.Sub(inv.Due).Hours() / 24))
			if days < 1 {
				acct.NotYetDue += amount
				continue
			}
			acct.Overdue += amount
			acct.OverdueDocs++
			acct.Weight += amount * float64(days)
			if days > acct.DaysOverdue {
				acct.DaysOverdue, acct.OldestDue = days, collectDay(inv.Due)
			}
			if perAccount <= 0 || len(acct.Invoices) < perAccount {
				acct.Invoices = append(acct.Invoices, OverdueDoc{
					ID: inv.ID, Number: inv.Number, Due: collectDay(inv.Due), DaysOverdue: days, Amount: round(amount),
				})
			}
		}
		// Credit beyond every invoice is the customer's money, not a debt.
		acct.Outstanding -= left
		if acct.Outstanding <= 0 && acct.Overdue <= 0 {
			continue
		}
		acct.Stage = policy.Stage(acct.DaysOverdue)
		weightedDays += acct.Weight
		summary.Outstanding += acct.Outstanding
		summary.Overdue += acct.Overdue
		summary.Accounts++
		total := stageTotals[acct.Stage]
		if total == nil {
			total = &StageTotal{Stage: acct.Stage}
			stageTotals[acct.Stage] = total
		}
		total.Accounts++
		total.Overdue += acct.Overdue
		if acct.Overdue > 0 {
			summary.OverdueAccounts++
			acct.Outstanding, acct.Overdue = round(acct.Outstanding), round(acct.Overdue)
			acct.NotYetDue, acct.Credits = round(acct.NotYetDue), round(acct.Credits)
			acct.Weight = round(acct.Weight)
			worklist = append(worklist, acct)
		}
	}
	if summary.Overdue > 0 {
		summary.AverageDaysOverdue = math.Round(weightedDays/summary.Overdue*10) / 10
	}
	if summary.Outstanding > 0 {
		summary.OverdueShare = math.Round(summary.Overdue/summary.Outstanding*1000) / 10
	}
	summary.Outstanding, summary.Overdue = round(summary.Outstanding), round(summary.Overdue)
	for _, stage := range Stages {
		total := stageTotals[stage]
		if total == nil {
			total = &StageTotal{Stage: stage}
		}
		total.Overdue = round(total.Overdue)
		summary.Stages = append(summary.Stages, *total)
	}
	sort.SliceStable(worklist, func(i, j int) bool {
		if worklist[i].Weight != worklist[j].Weight {
			return worklist[i].Weight > worklist[j].Weight
		}
		return worklist[i].PartyID < worklist[j].PartyID
	})
	return worklist, summary
}

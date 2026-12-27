package service

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// Reasons a journal is put forward for review.
const (
	// AnomalyDuplicate: another journal of the same day posts the same lines.
	AnomalyDuplicate = "duplicate"
	// AnomalyAmount: a line far above what its account usually takes.
	AnomalyAmount = "unusual_amount"
	// AnomalyPairing: accounts that have each been used, never together.
	AnomalyPairing = "new_pairing"
	// AnomalyBackdated: posted long after the day it is dated.
	AnomalyBackdated = "backdated"
	// AnomalyPostdated: dated well after the day it was posted.
	AnomalyPostdated = "postdated"
	// AnomalyRound: a journal entered by hand for a large round sum.
	AnomalyRound = "round_amount"
)

// Severities, and what each counts for when journals are ranked.
const (
	SeverityHigh   = "high"
	SeverityMedium = "medium"
	SeverityLow    = "low"
)

var severityWeight = map[string]int{SeverityHigh: 4, SeverityMedium: 2, SeverityLow: 1}

// Thresholds of the checks.
const (
	// anomalyMinHistory is how many earlier lines an account needs before one
	// of its amounts can be called unusual.
	anomalyMinHistory = 10
	// anomalyAmountScore is the modified z-score (Iglewicz and Hoaglin) past
	// which an amount is an outlier, on the scale of the amounts' logarithms.
	anomalyAmountScore = 3.5
	// anomalyAmountFactor is how many times the account's typical amount a
	// line must also be: a tight history makes a small step look far out.
	anomalyAmountFactor = 3.0
	// anomalyPairHistory is how many earlier lines each account of a pair
	// needs before their never having met means something.
	anomalyPairHistory = 5
	// anomalyPairs caps the account pairs checked on one journal.
	anomalyPairs = 24
	// anomalyRecentLines is how much of an account's history an amount is
	// held against: its most recent lines. What a busy account took years ago
	// says little about what is usual now.
	anomalyRecentLines   = 2000
	anomalyBackdatedDays = 30
	anomalyPostdatedDays = 7
	// anomalyRoundUnit: a round sum is a whole multiple of this, and at least
	// anomalyRoundFloor.
	anomalyRoundUnit  = 1000.0
	anomalyRoundFloor = 5000.0
	// benfordMinLines is the fewest amounts a first-digit test says anything
	// about. The bands the deviation is read against assume a large sample:
	// with a few hundred amounts that follow the law exactly, a third of
	// samples still land in the worst band by chance; from a thousand on
	// almost none do.
	benfordMinLines = 1000
)

// LedgerLine is one side of a posted journal on one account.
type LedgerLine struct {
	AccountID string
	Debit     float64
	Credit    float64
}

// LedgerJournal is a posted journal. Days are midnight UTC of the company's
// calendar date; a zero Posted is not known.
type LedgerJournal struct {
	ID          string
	Number      string
	Description string
	PostedBy    string
	// Date is the accounting day and Posted the day it was entered.
	Date   time.Time
	Posted time.Time
	// Manual: entered by a person, not written by a sale, a bill or a run.
	Manual bool
	// Reversal: it undoes another journal line for line, or was itself
	// undone. The pair nets to nothing and is not judged.
	Reversal bool
	// Document is what the journal was posted for ("invoice:<id>"), and
	// Undoes what a reversal takes back: a journal ("journal:<id>") or a
	// document. Both may be empty. See MarkUndone.
	Document string
	Undoes   string
	Lines    []LedgerLine
}

// MarkUndone marks as reversals the journals a reversal takes back. Voiding
// an invoice, a payment or a sale posts a reversal and leaves the original
// journal as it was: without this the pair would be judged as if the
// original still stood (a payment keyed twice, one voided, would still read
// as a duplicate).
func MarkUndone(journals []LedgerJournal) {
	undone := map[string]bool{}
	for _, j := range journals {
		if j.Reversal && j.Undoes != "" {
			undone[j.Undoes] = true
		}
	}
	if len(undone) == 0 {
		return
	}
	for i := range journals {
		j := &journals[i]
		if !j.Reversal && (undone["journal:"+j.ID] || (j.Document != "" && undone[j.Document])) {
			j.Reversal = true
		}
	}
}

// AnomalyReason is one thing that stands out about a journal.
type AnomalyReason struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	// Detail says what was found, in words. AccountID is the account it is
	// about and OtherAccountID the second account of a pairing; TwinID is
	// the journal a duplicate repeats. The names are filled in by the report.
	Detail           string  `json:"detail"`
	AccountID        string  `json:"account_id,omitempty"`
	AccountName      string  `json:"account_name,omitempty"`
	OtherAccountID   string  `json:"other_account_id,omitempty"`
	OtherAccountName string  `json:"other_account_name,omitempty"`
	TwinID           string  `json:"twin_id,omitempty"`
	Amount           float64 `json:"amount,omitempty"`
	// Typical is the account's usual amount an unusual one is held against.
	Typical float64 `json:"typical,omitempty"`
}

// LedgerFlag is a journal put forward for review with why.
type LedgerFlag struct {
	JournalID   string `json:"journal_id"`
	Number      string `json:"number"`
	Description string `json:"description"`
	Date        string `json:"date"`
	Posted      string `json:"posted"`
	PostedBy    string `json:"posted_by"`
	Manual      bool   `json:"manual"`
	// Amount is the journal's total debit.
	Amount  float64         `json:"amount"`
	Reasons []AnomalyReason `json:"reasons"`
	// Severity is the gravest of the reasons and Score their weights added
	// up: what orders the list.
	Severity string `json:"severity"`
	Score    int    `json:"score"`
}

// AnomalySummary counts what was read and found.
type AnomalySummary struct {
	Journals int `json:"journals"`
	Manual   int `json:"manual"`
	Flagged  int `json:"flagged"`
	// ByKind counts the journals each reason was found on.
	ByKind map[string]int `json:"by_kind"`
}

func lineAmount(l LedgerLine) float64 { return math.Max(l.Debit, l.Credit) }

// sideKey names one side of an account: its debits or its credits.
func sideKey(l LedgerLine) string {
	if l.Credit > l.Debit {
		return l.AccountID + "|credit"
	}
	return l.AccountID + "|debit"
}

func journalTotal(j LedgerJournal) float64 {
	var total float64
	for _, l := range j.Lines {
		total += l.Debit
	}
	return total
}

// signature is a journal's lines as one string: the same for two journals
// that post the same amounts to the same sides of the same accounts.
func signature(j LedgerJournal) string {
	parts := make([]string, 0, len(j.Lines))
	for _, l := range j.Lines {
		if l.Debit == 0 && l.Credit == 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s|%.4f|%.4f", l.AccountID, l.Debit, l.Credit))
	}
	sort.Strings(parts)
	return strings.Join(parts, ";")
}

func pairKey(debit, credit string) string { return debit + ">" + credit }

// sides are the accounts a journal debits and credits, each once, in order.
func sides(j LedgerJournal) (debits, credits []string) {
	seenD, seenC := map[string]bool{}, map[string]bool{}
	for _, l := range j.Lines {
		if l.AccountID == "" {
			continue
		}
		if l.Debit > 0 && !seenD[l.AccountID] {
			seenD[l.AccountID] = true
			debits = append(debits, l.AccountID)
		}
		if l.Credit > 0 && !seenC[l.AccountID] {
			seenC[l.AccountID] = true
			credits = append(credits, l.AccountID)
		}
	}
	sort.Strings(debits)
	sort.Strings(credits)
	return debits, credits
}

func anomalyDay(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

// DetectAnomalies reads posted journals and puts forward the ones in the
// window [from, today] that an accountant would want to look at twice. The
// journals dated before the window are the history the window is held
// against: what each account usually takes and which accounts have met. A
// journal entered by hand inside the window for a day before it is judged
// too: that is what backdating looks like.
//
//   - duplicate: a journal entered by hand posts the same amounts to the same
//     sides of the same accounts as another journal of the same day (a
//     reversal and what it reverses do not, and nor do two journals the
//     system wrote: two sales of one item are not a mistake).
//   - unusual_amount: a line at least three times what that side of its
//     account usually takes, above anything it has taken before, and an
//     outlier among its earlier lines.
//   - new_pairing: a journal entered by hand debits one account and credits
//     another that have each been used before, never together.
//   - backdated, postdated: entered by hand long after, or well before, the
//     day it is dated.
//   - round_amount: entered by hand for a large round sum.
//
// A reason is a prompt to look, not a finding of error. The journals come
// most pressing first: by the weight of their reasons, then by amount.
func DetectAnomalies(journals []LedgerJournal, from, today time.Time) ([]LedgerFlag, AnomalySummary) {
	summary := AnomalySummary{ByKind: map[string]int{}}
	ordered := append([]LedgerJournal(nil), journals...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if !ordered[i].Date.Equal(ordered[j].Date) {
			return ordered[i].Date.Before(ordered[j].Date)
		}
		return ordered[i].ID < ordered[j].ID
	})

	// What is known before each journal: every earlier line of each side of
	// each account (what a bank account pays out says nothing about what it
	// takes in), how often each account was used at all, and every pair of
	// accounts a journal has put on opposite sides. A journal that was undone
	// teaches nothing: a mistake and its reversal are not what is usual.
	history := map[string][]float64{}
	used := map[string]int{}
	met := map[string]bool{}
	learn := func(j LedgerJournal) {
		if j.Reversal {
			return
		}
		for _, l := range j.Lines {
			if amount := lineAmount(l); l.AccountID != "" && amount > 0 {
				history[sideKey(l)] = append(history[sideKey(l)], amount)
				used[l.AccountID]++
			}
		}
		debits, credits := sides(j)
		for _, d := range debits {
			for _, c := range credits {
				met[pairKey(d, c)] = true
			}
		}
	}

	// An account's spread changes only when a day adds lines to its history.
	type measured struct {
		lines int
		spread
	}
	spreads := map[string]measured{}
	usual := func(account string) spread {
		lines := history[account]
		if cached, ok := spreads[account]; ok && cached.lines == len(lines) {
			return cached.spread
		}
		recent := lines
		if len(recent) > anomalyRecentLines {
			recent = recent[len(recent)-anomalyRecentLines:]
		}
		s := spreadOf(recent)
		spreads[account] = measured{lines: len(lines), spread: s}
		return s
	}

	// A journal is judged when it is dated in the window, or was entered by
	// hand in the window for an earlier day: backdating puts a journal's date
	// behind the window for good, so it is looked for by the day it was
	// entered.
	inWindow := func(day time.Time) bool { return !day.Before(from) && !day.After(today) }
	judged := func(j LedgerJournal) bool {
		if inWindow(j.Date) {
			return true
		}
		return j.Manual && j.Date.Before(from) && !j.Posted.IsZero() && inWindow(j.Posted)
	}

	twins := map[string][]int{}
	var window []int
	for i, j := range ordered {
		if !judged(j) {
			continue
		}
		window = append(window, i)
		if sig := signature(j); sig != "" && !j.Reversal {
			key := anomalyDay(j.Date) + "#" + sig
			twins[key] = append(twins[key], i)
		}
	}
	// Only a journal entered by hand is a duplicate. Every sale of the same
	// item at the same price posts the same lines as the last one: forty of
	// them in a day are forty sales.
	twinOf := map[int]int{}
	for _, group := range twins {
		if len(group) < 2 {
			continue
		}
		for n, i := range group {
			if ordered[i].Manual {
				twinOf[i] = group[(n+1)%len(group)]
			}
		}
	}

	flags := make([]LedgerFlag, 0)
	next := 0
	for _, i := range window {
		// Everything dated before this journal's day is its history.
		for next < len(ordered) && ordered[next].Date.Before(ordered[i].Date) {
			learn(ordered[next])
			next++
		}
		j := ordered[i]
		summary.Journals++
		if j.Manual {
			summary.Manual++
		}
		var reasons []AnomalyReason
		total := journalTotal(j)

		if twin, has := twinOf[i]; has {
			severity := SeverityHigh
			other := ordered[twin]
			name := other.Number
			if name == "" {
				name = "another journal"
			}
			reasons = append(reasons, AnomalyReason{
				Kind: AnomalyDuplicate, Severity: severity, TwinID: other.ID, Amount: money.Round(total, money.MaxDecimals),
				Detail: "Posts the same lines on the same day as " + name + ".",
			})
		}

		if !j.Reversal {
			var worst *AnomalyReason
			var worstRatio float64
			var worstIsDebit bool
			for _, l := range j.Lines {
				amount := lineAmount(l)
				typical, far := usual(sideKey(l)).unusual(amount)
				if !far {
					continue
				}
				ratio := amount / typical
				isDebit := l.Debit >= l.Credit
				preferTie := worst != nil && ratio == worstRatio &&
					((isDebit && !worstIsDebit) || (isDebit == worstIsDebit && l.AccountID < worst.AccountID))
				if worst == nil || ratio > worstRatio || preferTie {
					worstRatio, worstIsDebit = ratio, isDebit
					worst = &AnomalyReason{
						Kind: AnomalyAmount, Severity: SeverityMedium, AccountID: l.AccountID,
						Amount: money.Round(amount, money.MaxDecimals), Typical: money.Round(typical, money.MaxDecimals),
						Detail: fmt.Sprintf("%.0f times what this account usually takes.", ratio),
					}
				}
			}
			if worst != nil {
				if worstRatio >= 10 {
					worst.Severity = SeverityHigh
				}
				reasons = append(reasons, *worst)
			}
		}

		if j.Manual && !j.Reversal {
			debits, credits := sides(j)
			checked := 0
		pairs:
			for _, d := range debits {
				for _, c := range credits {
					if checked++; checked > anomalyPairs {
						break pairs
					}
					if d == c || met[pairKey(d, c)] || met[pairKey(c, d)] ||
						used[d] < anomalyPairHistory || used[c] < anomalyPairHistory {
						continue
					}
					reasons = append(reasons, AnomalyReason{
						Kind: AnomalyPairing, Severity: SeverityLow, AccountID: d, OtherAccountID: c,
						Detail: "Debits and credits two accounts that have not been used together before.",
					})
					break pairs
				}
			}
			if !j.Posted.IsZero() {
				switch lag := int(math.Round(j.Posted.Sub(j.Date).Hours() / 24)); {
				case lag > anomalyBackdatedDays:
					reasons = append(reasons, AnomalyReason{
						Kind: AnomalyBackdated, Severity: SeverityMedium,
						Detail: fmt.Sprintf("Entered %d days after the day it is dated.", lag),
					})
				case lag < -anomalyPostdatedDays:
					reasons = append(reasons, AnomalyReason{
						Kind: AnomalyPostdated, Severity: SeverityLow,
						Detail: fmt.Sprintf("Dated %d days after the day it was entered.", -lag),
					})
				}
			}
			if total >= anomalyRoundFloor && math.Mod(money.Round(total, money.MaxDecimals), anomalyRoundUnit) == 0 {
				reasons = append(reasons, AnomalyReason{
					Kind: AnomalyRound, Severity: SeverityLow, Amount: money.Round(total, money.MaxDecimals),
					Detail: "Entered by hand for a round sum.",
				})
			}
		}

		if len(reasons) == 0 {
			continue
		}
		flag := LedgerFlag{
			JournalID: j.ID, Number: j.Number, Description: j.Description, Date: anomalyDay(j.Date),
			Posted: anomalyDay(j.Posted), PostedBy: j.PostedBy, Manual: j.Manual, Amount: money.Round(total, money.MaxDecimals),
			Reasons: reasons, Severity: SeverityLow,
		}
		for _, reason := range reasons {
			flag.Score += severityWeight[reason.Severity]
			if severityWeight[reason.Severity] > severityWeight[flag.Severity] {
				flag.Severity = reason.Severity
			}
			summary.ByKind[reason.Kind]++
		}
		// A round sum alone, on a journal nothing else is odd about, is how
		// accruals and transfers look: it adds to a case, it does not make one.
		if len(reasons) == 1 && reasons[0].Kind == AnomalyRound {
			summary.ByKind[AnomalyRound]--
			continue
		}
		flags = append(flags, flag)
	}
	for kind, count := range summary.ByKind {
		if count == 0 {
			delete(summary.ByKind, kind)
		}
	}
	summary.Flagged = len(flags)
	sort.SliceStable(flags, func(a, b int) bool {
		switch {
		case flags[a].Score != flags[b].Score:
			return flags[a].Score > flags[b].Score
		case flags[a].Amount != flags[b].Amount:
			return flags[a].Amount > flags[b].Amount
		case flags[a].Date != flags[b].Date:
			return flags[a].Date > flags[b].Date
		default:
			return flags[a].JournalID < flags[b].JournalID
		}
	})
	return flags, summary
}

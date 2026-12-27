package service

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func answered(action, reason string, notify bool) dunningPolicyResult {
	return dunningPolicyResult{usedLogic: true, action: action, reason: reason, notifyCustomer: notify}
}

// The rule is asked every day. A letter goes out at once and then every week for
// as long as it stays the answer, and is waited for until it counts; the customer
// hears about anything else once.
func TestDunningRecordWritesOnlyAboutSomethingNew(t *testing.T) {
	record := dunningRecord{}.about(day("2026-12-01"))
	for _, step := range []struct {
		on     string
		before int
		answer dunningPolicyResult
		status string
		write  bool
		made   int
	}{
		{"2026-12-02", 0, answered(dunningRetry, "First reminder", false), "active", true, 1},
		{"2026-12-02", 0, answered(dunningRetry, "First reminder", false), "active", false, 1},
		{"2026-12-03", 0, answered(dunningRetry, "First reminder", false), "active", false, 1},
		{"2026-12-08", 0, answered(dunningRetry, "First reminder", false), "overdue", false, 1},
		{"2026-12-09", 1, answered(dunningRetry, "First reminder", false), "overdue", true, 2},
		{"2026-12-10", 1, answered(dunningRetry, "Second reminder", false), "overdue", true, 3},
		{"2026-12-11", 2, dunningPolicyResult{}, "overdue", false, 3},
		{"2026-12-12", 2, answered(dunningRetry, "Second reminder", true), "overdue", true, 4},
		{"2026-12-13", 3, answered(dunningRetry, "Second reminder", true), "active", true, 4},
		{"2026-12-14", 3, answered(dunningGrace, "", false), "active", false, 4},
		{"2026-12-19", 4, answered(dunningSuspend, "Unpaid for two weeks", true), "active", true, 4},
		{"2026-12-20", 4, answered(dunningSuspend, "Unpaid for two weeks", true), "active", false, 4},
		{"2026-12-21", 4, answered(dunningSuspend, "Unpaid for two weeks", true), "paused", true, 4},
		{"2026-12-22", 4, answered(dunningSuspend, "Unpaid for two weeks", true), "paused", false, 4},
	} {
		record = record.about(day("2026-12-01"))
		if got := record.retriesBefore(day(step.on)); got != step.before {
			t.Fatalf("%s: the rule reads %d retries, want %d (%+v)", step.on, got, step.before, record)
		}
		next, write := record.next(step.answer, step.status, day(step.on))
		if write != step.write || next.RetriesMade != step.made {
			t.Fatalf("%s: write=%v after %d retries, want %v after %d (%+v)", step.on, write, next.RetriesMade, step.write, step.made, next)
		}
		record = next
	}
	if later := record.about(day("2027-01-01")); later.RetriesMade != 0 || later.Action != "" {
		t.Fatalf("the next unpaid invoice starts with %+v, want nothing asked yet", later)
	}
}

// Only a subscription the rule paused waits to be started again.
func TestDunningRecordResumesOnlyWhatIsPaused(t *testing.T) {
	answer := answered(dunningSuspend, "", false)
	answer.resumeWhenPaid = true
	for status, want := range map[string]bool{subscriptionStatusActive: false, subscriptionStatusPaused: true} {
		if next, _ := (dunningRecord{}).next(answer, status, day("2026-12-02")); next.ResumeWhenPaid != want {
			t.Errorf("%s: the record is %+v, want resume_when_paid %v", status, next, want)
		}
	}
}

// A subscription the rule paused stays paused while anything is unpaid, and
// starts again as the last pause said, whatever the rule answers meanwhile.
func TestDunningRecordRemembersThePause(t *testing.T) {
	pause := answered(dunningSuspend, "Unpaid for two weeks", false)
	pause.resumeWhenPaid = true
	paused, _ := dunningRecord{}.about(day("2026-12-01")).next(pause, subscriptionStatusPaused, day("2026-12-15"))
	for what, later := range map[string]struct {
		due    string
		answer dunningPolicyResult
		resume bool
	}{
		"no row fits any more":                     {"2026-12-01", dunningPolicyResult{}, true},
		"another letter":                           {"2026-12-01", answered(dunningRetry, "", false), true},
		"the oldest invoice is paid, no row fits":  {"2026-12-10", dunningPolicyResult{}, true},
		"the oldest invoice is paid, a letter":     {"2026-12-10", answered(dunningRetry, "", false), true},
		"a pause that somebody has to end":         {"2026-12-01", answered(dunningSuspend, "Unpaid for a month", false), false},
		"the oldest is paid, a pause as it was":    {"2026-12-10", pause, true},
		"the oldest is paid, a pause for somebody": {"2026-12-10", answered(dunningSuspend, "", false), false},
	} {
		next, _ := paused.about(day(later.due)).next(later.answer, subscriptionStatusPaused, day("2026-12-20"))
		kept := map[string]any{dunningField: paused}
		maps.Copy(kept, dunningPatch(kept, &next, nil))
		if got := dunningRecordOf(kept); got.Status != subscriptionStatusPaused || got.ResumeWhenPaid != later.resume {
			t.Errorf("%s: the record is %+v, want it paused and resume_when_paid %v", what, got, later.resume)
		}
	}
}

// What could not be told stays on the record until something else is told.
func TestDunningRecordKeepsWhyNobodyWasTold(t *testing.T) {
	first, _ := dunningRecord{}.about(day("2026-12-01")).next(answered(dunningRetry, "", false), "active", day("2026-12-02"))
	first.Problem = "no address"
	if second, _ := first.next(answered(dunningRetry, "", false), "active", day("2026-12-03")); second.Problem != "no address" {
		t.Fatalf("the next day the record is %+v, want the problem kept", second)
	}
	if again, _ := first.next(answered(dunningRetry, "", false), "active", day("2026-12-09")); again.Problem != "" {
		t.Fatalf("a new try starts with %+v, want no problem yet", again)
	}
}

func TestDunningPatch(t *testing.T) {
	decision := logicinvoke.Decision{Key: subscriptionsDunningPolicyLogicKey, Source: "company", Revision: 2, Outcome: "retry"}
	other := logicinvoke.Decision{Key: "record.customersubscription.create", Source: "company", Outcome: "allowed"}
	record := dunningRecord{DueSince: "2026-12-01", Action: dunningRetry, Status: "active", RetriesMade: 1, AskedOn: "2026-12-02"}

	patch := dunningPatch(map[string]any{logicinvoke.DecisionsField: []logicinvoke.Decision{other}}, &record, []logicinvoke.Decision{decision})
	kept := map[string]any{}
	blob, err := json.Marshal(patch)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(blob, &kept); err != nil {
		t.Fatal(err)
	}
	if dunningRecordOf(kept) != record {
		t.Fatalf("kept %s, want the record", blob)
	}
	if list := logicinvoke.DecisionsFromPayload(kept); len(list) != 2 || list[0] != other || list[1] != decision {
		t.Fatalf("kept the decisions %+v, want the other rule's beside this one", list)
	}
	if again := dunningPatch(kept, &record, []logicinvoke.Decision{decision}); again != nil {
		t.Fatalf("the same answer changes %v, want nothing", again)
	}
	paid := dunningPatch(kept, nil, nil)
	if value, ok := paid[dunningField]; !ok || value != nil || len(paid) != 1 {
		t.Fatalf("once paid the change is %v, want the record taken away", paid)
	}
	if untouched := dunningPatch(map[string]any{"note": "x"}, nil, nil); untouched != nil {
		t.Fatalf("a subscription no rule decided changes %v, want nothing", untouched)
	}
}

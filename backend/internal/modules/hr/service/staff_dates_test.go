package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
)

func TestReminderDay(t *testing.T) {
	for days, want := range map[int]int{61: -1, 60: 60, 31: 60, 30: 30, 8: 30, 7: 7, 1: 7, 0: 0, -7: 0, -8: -1} {
		got, due := reminderDay(days)
		if !due {
			got = -1
		}
		if got != want {
			t.Errorf("%d days left: reminder %d, want %d", days, got, want)
		}
	}
}

func TestDateSentence(t *testing.T) {
	for want, d := range map[string]types.StaffDate{
		"work permit expires on 3 January 2027 (in 12 days)": {Kind: types.StaffDateDocument, What: "work_permit", DueOn: "2027-01-03", DaysLeft: 12},
		"Forklift card expired on 3 January 2027":            {Kind: types.StaffDateDocument, What: "Forklift card", DueOn: "2027-01-03", DaysLeft: -2},
		"contract ends today":                                {Kind: types.StaffDateContract, What: "fixed_term", DueOn: "2027-01-03"},
		"probation period ends tomorrow":                     {Kind: types.StaffDateProbation, DueOn: "2027-01-03", DaysLeft: 1},
		"training First aid expires tomorrow":                {Kind: types.StaffDateTraining, What: "First aid", DueOn: "2027-01-03", DaysLeft: 1},
	} {
		if got := dateSentence(d); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestStaffDatesSQLSupersedesPermanentDocsAndIgnoresArchivedTraining(t *testing.T) {
	for _, needle := range []string{
		"n.expires_on IS NULL AND n.created_at >= d.created_at",
		"AND NOT COALESCE(n.archived, false)",
	} {
		if !containsSubstring(staffDatesSQL, needle) {
			t.Errorf("staffDatesSQL missing %q", needle)
		}
	}
}

func containsSubstring(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && func() bool {
		for i := 0; i <= len(haystack)-len(needle); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	}())
}

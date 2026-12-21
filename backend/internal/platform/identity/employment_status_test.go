package identity

import "testing"

func TestEmploymentWorksTill(t *testing.T) {
	for status, want := range map[string]bool{
		"": true, "active": true, " Active ": true, "Probation": true,
		"on_leave": false, "inactive": false, "resigned": false, "terminated": false, "suspended": false, "other": false,
	} {
		if got := EmploymentWorksTill(status); got != want {
			t.Errorf("EmploymentWorksTill(%q) = %v, want %v", status, got, want)
		}
	}
}

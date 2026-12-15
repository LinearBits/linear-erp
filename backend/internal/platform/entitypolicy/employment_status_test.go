package entitypolicy

import "testing"

func TestNormalizeEmploymentStatus(t *testing.T) {
	for raw, want := range map[string]string{" Active ": "active", "ON_LEAVE": "on_leave", "resigned": "resigned"} {
		if got, ok := NormalizeEmploymentStatus(raw); !ok || got != want {
			t.Errorf("%q: got %q %v, want %q", raw, got, ok, want)
		}
	}
	// 'deleted' was the old soft-delete marker; employees are archived now.
	for _, raw := range []string{"", "deleted", "fired"} {
		if _, ok := NormalizeEmploymentStatus(raw); ok {
			t.Errorf("%q: accepted", raw)
		}
	}
	if got := EmploymentStatusList(); got != "active, probation, on_leave, inactive, terminated, resigned" {
		t.Errorf("list = %q", got)
	}
}

package identity

import "testing"

func TestAccountUsable(t *testing.T) {
	off, on := false, true
	for _, tc := range []struct {
		isActive *bool
		status   string
		want     bool
	}{
		{nil, "active", true},
		{nil, "", true},
		{&on, " Active ", true},
		{&off, "active", false},
		{nil, "suspended", false},
		{nil, "inactive", false},
		{nil, "terminated", false},
		{nil, "deactivated", false},
		{nil, "deleted", false},
		{nil, "banned", false},
		{nil, "locked", false},
		{nil, "disabled", false},
		// Statuses login used to let through while every request refused them.
		{nil, "pending", false},
		{nil, "invited", false},
		{nil, "pending_verification", false},
	} {
		if got := AccountUsable(tc.isActive, tc.status); got != tc.want {
			t.Errorf("AccountUsable(%v, %q) = %v, want %v", tc.isActive, tc.status, got, tc.want)
		}
	}
}

func TestUsableAccountSQLNamesTheAlias(t *testing.T) {
	want := "COALESCE(u.is_active, TRUE) AND LOWER(BTRIM(COALESCE(u.status, ''))) IN ('', 'active')"
	if got := UsableAccountSQL("u"); got != want {
		t.Fatalf("UsableAccountSQL(u) = %q", got)
	}
}

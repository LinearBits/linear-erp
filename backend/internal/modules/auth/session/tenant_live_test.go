package session

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

// A suspended or deleted workspace is refused with its own error, never
// let in to fail later as an "expired session".
func TestCheckTenantLive(t *testing.T) {
	for _, tc := range []struct {
		state string
		want  error
	}{
		{"active", nil},
		{"", nil},
		{"suspended", types.ErrWorkspaceSuspended},
		{"deleted", types.ErrWorkspaceDeleted},
	} {
		s := newTestService(Deps{Users: &fakeUserRepo{tenantLifecycle: tc.state}})
		err := s.checkTenantLive(context.Background(), "tenant-1")
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Fatalf("state %q: got %v want %v", tc.state, err, tc.want)
		}
	}
}

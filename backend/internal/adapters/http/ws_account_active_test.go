package http

import (
	"context"
	"errors"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type fixedStatusChecker struct {
	active bool
	err    error
	asked  []string
}

func (c *fixedStatusChecker) IsUserActive(_ context.Context, userID, tenantID string) (bool, error) {
	c.asked = append(c.asked, userID+"@"+tenantID)
	return c.active, c.err
}

// A socket handshake is refused for a deactivated account or a suspended
// workspace, as every API request is.
func TestWSHandshakeChecksAccountStatus(t *testing.T) {
	saved := platformauth.GetUserStatusChecker()
	t.Cleanup(func() { platformauth.SetUserStatusChecker(saved) })
	claims := &platformauth.Claims{UserID: "u1", TenantID: "t1"}

	inactive := &fixedStatusChecker{active: false}
	platformauth.SetUserStatusChecker(inactive)
	if err := wsAccountActive(context.Background(), claims); apperr.HTTPStatus(err) != 401 {
		t.Fatalf("suspended workspace: got %v, want 401", err)
	}
	if len(inactive.asked) != 1 || inactive.asked[0] != "u1@t1" {
		t.Fatalf("the check must name the token's user and tenant: %v", inactive.asked)
	}

	platformauth.SetUserStatusChecker(&fixedStatusChecker{active: true})
	if err := wsAccountActive(context.Background(), claims); err != nil {
		t.Fatalf("active account: %v", err)
	}

	platformauth.SetUserStatusChecker(&fixedStatusChecker{err: errors.New("db down")})
	if err := wsAccountActive(context.Background(), claims); apperr.HTTPStatus(err) != 503 {
		t.Fatalf("a failed check must not admit the socket: %v", err)
	}

	apiKey := &fixedStatusChecker{active: false}
	platformauth.SetUserStatusChecker(apiKey)
	if err := wsAccountActive(context.Background(), &platformauth.Claims{UserID: "apikey:k1", TenantID: "t1"}); err != nil || len(apiKey.asked) != 0 {
		t.Fatalf("API keys are not user rows: %v %v", err, apiKey.asked)
	}
}

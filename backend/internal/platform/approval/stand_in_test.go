package approval

import (
	"testing"
	"time"
)

func TestIssueAndVerifyOnBehalfOfStandIn(t *testing.T) {
	SetSigningSecret("test-secret-stand-in-0123456789abcdef")
	t.Cleanup(func() { SetSigningSecret("") })

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	amt := 50.0
	tok, err := Issue("stand-in-user", "t1", "c1", Binding{
		Action:          ActionApplyDiscount,
		ResourceID:      "sess-1",
		Amount:          &amt,
		RequesterUserID: "cashier-1",
		OnBehalfOf:      "manager-1",
	}, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	claims, err := Verify(tok, "t1", "c1", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.ApproverUserID != "stand-in-user" || claims.OnBehalfOf != "manager-1" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if got := claims.AuthorityUserID(); got != "manager-1" {
		t.Fatalf("AuthorityUserID() = %q, want manager-1", got)
	}
	direct := Claims{ApproverUserID: "direct-manager"}
	if got := direct.AuthorityUserID(); got != "direct-manager" {
		t.Fatalf("direct AuthorityUserID() = %q, want direct-manager", got)
	}
}

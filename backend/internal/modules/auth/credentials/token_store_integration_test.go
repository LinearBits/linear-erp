//go:build integration

package credentials

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPostgresTokenStore runs the store against the migrated integration
// database as the RLS-bound role, with no tenant on the context: the anonymous
// apex-domain case of a password reset or email verification.
func TestPostgresTokenStore(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	st := NewPostgresTokenStore(testutil.OpenIntegrationRLSDBPool(t, ctx))

	tenantID := uuid.NewString()
	userID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'auth token test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1::uuid, $2, $1 || '@example.com', 'x')`, userID, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = $1`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	future := time.Now().Add(time.Hour)
	if err := st.Issue(ctx, TokenPasswordReset, userID, tenantID, authTokenHash("first"), future); err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := st.Issue(ctx, TokenPasswordReset, userID, tenantID, authTokenHash("second"), future); err != nil {
		t.Fatalf("reissue: %v", err)
	}
	if err := st.Issue(ctx, TokenEmailVerify, userID, tenantID, authTokenHash("verify"), future); err != nil {
		t.Fatalf("issue verification: %v", err)
	}

	if _, ok, err := st.Consume(ctx, TokenPasswordReset, authTokenHash("first")); err != nil || ok {
		t.Fatalf("replaced token consumed: ok=%v err=%v", ok, err)
	}
	if _, ok, err := st.Consume(ctx, TokenPasswordReset, authTokenHash("verify")); err != nil || ok {
		t.Fatalf("token consumed as the wrong kind: ok=%v err=%v", ok, err)
	}
	holder, ok, err := st.Consume(ctx, TokenPasswordReset, authTokenHash("second"))
	if err != nil || !ok {
		t.Fatalf("consume: ok=%v err=%v", ok, err)
	}
	if holder != (TokenHolder{UserID: userID, TenantID: tenantID}) {
		t.Fatalf("holder = %+v", holder)
	}
	if _, ok, err := st.Consume(ctx, TokenPasswordReset, authTokenHash("second")); err != nil || ok {
		t.Fatalf("token consumed twice: ok=%v err=%v", ok, err)
	}
	if _, ok, err := st.Consume(ctx, TokenEmailVerify, authTokenHash("verify")); err != nil || !ok {
		t.Fatalf("verification token not consumable: ok=%v err=%v", ok, err)
	}

	// An expired token is refused, and the next issue prunes it.
	if err := st.Issue(ctx, TokenEmailVerify, userID, tenantID, authTokenHash("stale"), future); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `UPDATE auth_tokens SET expires_at = now() - interval '1 minute' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.Consume(ctx, TokenEmailVerify, authTokenHash("stale")); err != nil || ok {
		t.Fatalf("expired token consumed: ok=%v err=%v", ok, err)
	}
	if err := st.Issue(ctx, TokenPasswordReset, userID, tenantID, authTokenHash("fresh"), future); err != nil {
		t.Fatal(err)
	}
	var stale int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM auth_tokens WHERE token_hash = $1`, authTokenHash("stale")).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale != 0 {
		t.Fatal("expired token was not pruned")
	}

	// Revoking ends the user's links of one kind only.
	if err := st.Issue(ctx, TokenEmailVerify, userID, tenantID, authTokenHash("verify-2"), future); err != nil {
		t.Fatal(err)
	}
	if err := st.Revoke(ctx, TokenPasswordReset, userID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, ok, err := st.Consume(ctx, TokenPasswordReset, authTokenHash("fresh")); err != nil || ok {
		t.Fatalf("revoked reset token consumed: ok=%v err=%v", ok, err)
	}
	if _, ok, err := st.Consume(ctx, TokenEmailVerify, authTokenHash("verify-2")); err != nil || !ok {
		t.Fatalf("verification token lost to a reset revoke: ok=%v err=%v", ok, err)
	}
}

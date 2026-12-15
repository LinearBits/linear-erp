package auth

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	authfunctions "github.com/LinearBits/linear-erp/internal/modules/auth/functions"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Exercises the public function entrypoints through token consumption, mirroring
// the browser forgot-password and verify-email flows without live SMTP.
func TestPasswordResetFlow_EndToEnd(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{
		usersByEmail: map[string]*types.User{
			"user@example.com": {ID: "u1", TenantID: "t1", Email: "user@example.com", FullName: "User"},
		},
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", TenantID: "t1", Email: "user@example.com", FullName: "User"},
		},
	}
	deps := testDeps(crud.NewCRUDPort(repo), userRepo, nil)
	deps.Config.AppBaseURL = "http://localhost:5173"
	deps.Config.CORSOrigins = []string{"http://localhost:5173"}
	tokens := newMemoryAuthTokenStore()
	svc := NewServices(deps, userRepo, WithAuthTokenStore(tokens), withTestMailer())

	reg := functions.NewRegistry()
	authfunctions.RegisterFunctions(reg, svc.FunctionDeps())

	payload, _ := json.Marshal(map[string]any{
		"email":   "user@example.com",
		"app_url": "http://localhost:5173",
	})
	out, err := reg.Dispatch(context.Background(), "requestPasswordReset", payload)
	if err != nil {
		t.Fatalf("requestPasswordReset: %v", err)
	}
	if out.(map[string]any)["success"] != true {
		t.Fatalf("out=%v", out)
	}

	if n := tokens.count("u1", credentials.TokenPasswordReset); n != 1 {
		t.Fatalf("requestPasswordReset stored %d tokens, want 1", n)
	}
	// The emailed token is not observable here; a known one replaces it.
	token := "known-reset-token"
	tokens.seed(credentials.TokenPasswordReset, "u1", "t1", token, time.Now().Add(time.Hour))

	hash, _ := bcrypt.GenerateFromPassword([]byte("OldPass1234!"), bcrypt.DefaultCost)
	userRepo.usersByID["u1"].PasswordHash = string(hash)

	if err := svc.Credentials.ResetUserPassword(context.Background(), token, "NewPass1234!"); err != nil {
		t.Fatalf("ResetUserPassword: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(userRepo.usersByID["u1"].PasswordHash), []byte("NewPass1234!")); err != nil {
		t.Fatal("password not updated")
	}

	resetPayload, _ := json.Marshal(map[string]any{"token": token, "new_password": "AnotherPass1234!"})
	if _, err := reg.Dispatch(context.Background(), "resetPasswordWithToken", resetPayload); err == nil {
		t.Fatal("expected consumed token to fail")
	}
}

func TestEmailVerificationFlow_EndToEnd(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	unverified := false
	userRepo := &stubUserRepo{
		usersByEmail: map[string]*types.User{
			"pending@example.com": {ID: "u1", Email: "pending@example.com", IsVerified: &unverified},
		},
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", Email: "pending@example.com", IsVerified: &unverified},
		},
	}
	deps := testDeps(crud.NewCRUDPort(repo), userRepo, nil)
	deps.Config.AppBaseURL = "http://localhost:5173"
	deps.Config.CORSOrigins = []string{"http://localhost:5173"}
	tokens := newMemoryAuthTokenStore()
	svc := NewServices(deps, userRepo, WithAuthTokenStore(tokens), withTestMailer())

	reg := functions.NewRegistry()
	authfunctions.RegisterFunctions(reg, svc.FunctionDeps())

	resendPayload, _ := json.Marshal(map[string]any{
		"email":   "pending@example.com",
		"app_url": "http://localhost:5173",
	})
	if _, err := reg.Dispatch(context.Background(), "resendVerificationEmail", resendPayload); err != nil {
		t.Fatalf("resendVerificationEmail: %v", err)
	}

	if n := tokens.count("u1", credentials.TokenEmailVerify); n != 1 {
		t.Fatalf("resendVerificationEmail stored %d tokens, want 1", n)
	}
	token := "verify-token-abc"
	tokens.seed(credentials.TokenEmailVerify, "u1", "", token, time.Now().Add(time.Hour))

	verifyPayload, _ := json.Marshal(map[string]any{"token": token})
	out, err := reg.Dispatch(context.Background(), "verifyEmail", verifyPayload)
	if err != nil {
		t.Fatalf("verifyEmail: %v", err)
	}
	if out.(map[string]any)["status"] != "verified" {
		t.Fatalf("out=%v", out)
	}
	if userRepo.usersByID["u1"].IsVerified == nil || !*userRepo.usersByID["u1"].IsVerified {
		t.Fatal("expected verified flag")
	}
}

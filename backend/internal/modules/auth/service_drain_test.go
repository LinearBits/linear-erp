package auth

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	sessionsvc "github.com/LinearBits/linear-erp/internal/modules/auth/session"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// blockingMailer holds every Send until release is closed, reporting on
// started when a send begins.
type blockingMailer struct {
	started chan struct{}
	release chan struct{}
}

func (*blockingMailer) Available() bool { return true }

func (m *blockingMailer) Send(ctx context.Context, _, _, _ string) error {
	m.started <- struct{}{}
	select {
	case <-m.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// startBackgroundEmail returns a service with one verification email in
// flight: SendEmailVerification returns while the send runs in the
// background, tracked for Drain, and the send holds until the returned
// release func is called. The send is released at test cleanup at the latest.
func startBackgroundEmail(t *testing.T) (*Services, func()) {
	t.Helper()
	mailer := &blockingMailer{started: make(chan struct{}, 1), release: make(chan struct{})}
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"u1": {ID: "u1", Email: "user@example.com", TenantID: "t1"},
	}}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository()), userRepo, nil), userRepo,
		WithAuthTokenStore(newMemoryAuthTokenStore()),
		WithEmailService(platformemail.NewService(mailer)),
	)

	if err := svc.Credentials.SendEmailVerification(context.Background(), "u1"); err != nil {
		t.Fatalf("SendEmailVerification: %v", err)
	}
	select {
	case <-mailer.started:
	case <-time.After(2 * time.Second):
		t.Fatal("background verification email never started")
	}

	released := false
	release := func() {
		if !released {
			released = true
			close(mailer.release)
		}
	}
	t.Cleanup(release)
	return svc, release
}

// TestServices_Drain_WaitsForBackgroundWork asserts the pluginkit.Shutdowner
// contract via AuthModule.Shutdown: Drain must block until fire-and-forget
// background goroutines (here a verification email send) finish before the
// caller proceeds to close the DB pool / Redis.
func TestServices_Drain_WaitsForBackgroundWork(t *testing.T) {
	s, release := startBackgroundEmail(t)
	finished := make(chan struct{})
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(finished)
		release()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := s.Drain(ctx); err != nil {
		t.Fatalf("Drain returned error: %v", err)
	}

	select {
	case <-finished:
	default:
		t.Fatal("Drain returned before the background goroutine finished")
	}
}

// TestServices_Drain_RespectsCallerDeadline asserts Drain returns the
// context error instead of blocking forever when background work never
// completes before the shutdown deadline.
func TestServices_Drain_RespectsCallerDeadline(t *testing.T) {
	// The email send is released only at cleanup, simulating work that
	// outlives shutdown.
	s, _ := startBackgroundEmail(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := s.Drain(ctx)
	if err == nil {
		t.Fatal("expected Drain to return the context deadline error")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Drain should return promptly once the caller deadline expires, took %v", elapsed)
	}
}

// TestServices_Drain_NoBackgroundWorkReturnsImmediately guards the
// common case (no in-flight background goroutines) so Drain does not
// introduce a spurious delay on every shutdown.
func TestServices_Drain_NoBackgroundWorkReturnsImmediately(t *testing.T) {
	s := &Services{Session: &sessionsvc.Service{}, Credentials: &credentials.Service{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	if err := s.Drain(ctx); err != nil {
		t.Fatalf("Drain returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("Drain with no background work should return near-instantly, took %v", elapsed)
	}
}

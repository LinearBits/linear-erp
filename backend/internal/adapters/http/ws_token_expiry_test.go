package http

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

type countingCloser struct{ closed atomic.Int32 }

func (c *countingCloser) Close() error { c.closed.Add(1); return nil }

func TestCloseWhenTokenExpires(t *testing.T) {
	expired := &platformauth.Claims{}
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Second))
	conn := &countingCloser{}
	closeWhenTokenExpires(&WSClient{done: make(chan struct{})}, conn, expired)
	if conn.closed.Load() != 1 {
		t.Fatal("a socket opened with an expired token must be closed")
	}

	soon := &platformauth.Claims{}
	soon.ExpiresAt = jwt.NewNumericDate(time.Now().Add(50 * time.Millisecond))
	conn = &countingCloser{}
	closeWhenTokenExpires(&WSClient{done: make(chan struct{})}, conn, soon)
	if conn.closed.Load() != 1 {
		t.Fatal("the socket must close when its token expires")
	}

	later := &platformauth.Claims{}
	later.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	conn = &countingCloser{}
	done := make(chan struct{})
	close(done)
	closeWhenTokenExpires(&WSClient{done: done}, conn, later)
	if conn.closed.Load() != 0 {
		t.Fatal("a socket that already ended is not closed again")
	}
}

func TestMonitorWSAccountStatus_ClosesOnInactive(t *testing.T) {
	saved := platformauth.GetUserStatusChecker()
	t.Cleanup(func() { platformauth.SetUserStatusChecker(saved) })

	checker := &fixedStatusChecker{active: false}
	platformauth.SetUserStatusChecker(checker)

	conn := &countingCloser{}
	client := &WSClient{tenantID: "t1", userID: "u1", done: make(chan struct{})}
	claims := &platformauth.Claims{UserID: "u1", TenantID: "t1"}

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		monitorWSAccountStatus(client, conn, claims, 10*time.Millisecond)
	}()

	select {
	case <-doneCh:
	case <-time.After(time.Second):
		close(client.done)
		t.Fatal("monitorWSAccountStatus did not close inactive socket in time")
	}
	if conn.closed.Load() != 1 {
		t.Fatalf("closed = %d, want 1", conn.closed.Load())
	}
}

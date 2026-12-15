package session

import (
	"context"
	"testing"
)

func TestResolveSessionIdleTimeout_ByRole(t *testing.T) {
	svc := &Service{}

	if p := svc.ResolveSessionIdleTimeout(context.Background(), "cashier"); p.IdleTimeoutMinutes != 480 {
		t.Fatalf("cashier: got %d, want 480", p.IdleTimeoutMinutes)
	}
	if p := svc.ResolveSessionIdleTimeout(context.Background(), "platform_admin"); p.IdleTimeoutMinutes != 120 {
		t.Fatalf("platform_admin: got %d, want 120", p.IdleTimeoutMinutes)
	}
	if p := svc.ResolveSessionIdleTimeout(context.Background(), "manager"); p.IdleTimeoutMinutes != defaultSessionIdleTimeoutMinutes {
		t.Fatalf("manager: got %d, want %d", p.IdleTimeoutMinutes, defaultSessionIdleTimeoutMinutes)
	}
	if p := svc.ResolveSessionIdleTimeout(context.Background(), "admin"); p.IdleTimeoutMinutes != defaultSessionIdleTimeoutMinutes {
		t.Fatalf("admin: got %d, want %d", p.IdleTimeoutMinutes, defaultSessionIdleTimeoutMinutes)
	}
}

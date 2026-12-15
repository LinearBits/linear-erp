package email

import (
	"context"
	"strings"
	"testing"
)

func TestRenderer_RenderAndWrappers(t *testing.T) {
	r := NewRenderer()
	_, err := r.Render("unknown", nil)
	if err == nil {
		t.Fatal()
	}
	html, err := r.RenderInvitation(
		InvitationData{CompanyName: "Co", InviterName: "I", InviteURL: "http://x", RecipientName: "R"},
	)
	if err != nil || html == "" {
		t.Fatal(err)
	}
	for _, want := range []string{"Accept invitation", ColorAccent, ProductName} {
		if !strings.Contains(html, want) {
			t.Fatalf("invitation missing %q", want)
		}
	}
	html, err = r.RenderPasswordReset(PasswordResetData{ResetURL: "http://r", UserName: "u", ExpiresIn: "1h"})
	if err != nil || html == "" {
		t.Fatal(err)
	}
	html, err = r.RenderNotification(NotificationData{Title: "T", Message: "M"})
	if err != nil || html == "" {
		t.Fatal(err)
	}
	html, err = r.RenderWelcome(WelcomeData{CompanyName: "Co", UserName: "u", LoginURL: "http://l"})
	if err != nil || html == "" {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Sign in") || !strings.Contains(html, ColorCanvas) {
		t.Fatalf("welcome missing brand chrome")
	}
	wrapped := WrapHTML("<p>inner</p>")
	if !strings.Contains(wrapped, "inner") || !strings.Contains(wrapped, ProductName) || strings.Contains(wrapped, "Linear Bits") {
		t.Fatalf("WrapHTML missing brand shell")
	}
}

func TestService_SendRaw_NotConfigured(t *testing.T) {
	ctx := context.Background()
	s := NewService(NewSender(Config{}))
	if s.Available() {
		t.Fatal()
	}
	if err := s.SendRaw(ctx, "a@b.com", "subj", "<p>x</p>"); err != nil {
		t.Fatal(err)
	}
}

func TestService_SendTemplate_InvalidTemplate(t *testing.T) {
	ctx := context.Background()
	s := NewService(NewSender(Config{Host: "h", From: "f@x.com", Port: 9}))
	_ = s.Available()
	if err := s.SendTemplate(ctx, "a@b.com", "s", "nope", nil); err == nil {
		t.Fatal()
	}
}

func TestService_Convenience(t *testing.T) {
	ctx := context.Background()
	s := NewService(NewSender(Config{}))
	_ = s.Renderer()
	if err := s.SendInvitation(ctx, "x@y.com", InvitationData{CompanyName: "C"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendPasswordReset(ctx, "x@y.com", PasswordResetData{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendNotification(ctx, "x@y.com", NotificationData{Title: "T"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendWelcome(ctx, "x@y.com", WelcomeData{CompanyName: "C"}); err != nil {
		t.Fatal(err)
	}
}

func TestNewService(t *testing.T) {
	s := NewService(NewSender(Config{}))
	if s == nil {
		t.Fatal()
	}
}

func TestReplaceOnce(t *testing.T) {
	if replaceOnce("ab{{BODY}}cd", "{{BODY}}", "X") != "abXcd" {
		t.Fatal()
	}
	if replaceOnce("no marker", "{{BODY}}", "X") != "no marker" {
		t.Fatal()
	}
}

func TestIsLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true,
		"smtp.example.com": false, "10.0.0.5": false, "": false,
	} {
		if got := isLoopbackHost(host); got != want {
			t.Errorf("isLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestRenderer_WelcomeNamesTheWorkspaceAddress(t *testing.T) {
	html, err := NewRenderer().Render(TemplateWelcome, WelcomeData{
		CompanyName:      "Nile Traders",
		UserName:         "Amira",
		LoginURL:         "https://nile.erpescape.com/login",
		WorkspaceAddress: "https://nile.erpescape.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Your workspace address is") || !strings.Contains(html, "https://nile.erpescape.com/login") {
		t.Fatalf("welcome email lacks the workspace address:\n%s", html)
	}
	plain, err := NewRenderer().Render(TemplateWelcome, WelcomeData{CompanyName: "Nile Traders", LoginURL: "https://x/login"})
	if err != nil || strings.Contains(plain, "workspace address") {
		t.Fatalf("address line shown without an address: %v", err)
	}
}

// Every notification email links to the settings where its type's email is
// turned off; the link is left out when the address is unknown.
func TestRenderNotification_ManageLink(t *testing.T) {
	r := NewRenderer()
	html, err := r.RenderNotification(NotificationData{Title: "T", Message: "M", ManageURL: "https://acme.example.test/notifications/preferences"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `href="https://acme.example.test/notifications/preferences"`) {
		t.Fatalf("manage link missing: %s", html)
	}
	html, err = r.RenderNotification(NotificationData{Title: "T", Message: "M"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "Choose which notifications") {
		t.Fatal("manage line shown without an address")
	}
}

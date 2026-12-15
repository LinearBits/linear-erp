package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestInviteURL_KeepsTheAppOriginsSchemeAndPort(t *testing.T) {
	cases := map[string]string{
		"http://localhost:5201":    "http://localhost:5201/accept-invite?token=tok",
		"https://app.example.com/": "https://app.example.com/accept-invite?token=tok",
		"app.example.com":          "https://app.example.com/accept-invite?token=tok",
		"":                         "/accept-invite?token=tok",
	}
	for base, want := range cases {
		if got := (&DefaultService{appBase: base}).inviteURL(context.Background(), "", "tok"); got != want {
			t.Errorf("appBase %q: inviteURL = %q, want %q", base, got, want)
		}
	}
}

type hostLookup struct {
	plugincaps.SystemLookupPort
	hosts map[string]string
}

func (h hostLookup) GetTenant(_ context.Context, id string) (map[string]any, error) {
	if host, ok := h.hosts[id]; ok {
		return map[string]any{"host": host}, nil
	}
	return nil, nil
}

func TestInviteURL_OpensTheTenantsWorkspace(t *testing.T) {
	lookup := hostLookup{hosts: map[string]string{"t1": "cairohome"}}
	dev := (&DefaultService{appBase: "http://localhost:5711"}).WithWorkspaceAddresses(lookup, "http://localhost:5711", "localhost")
	if got, want := dev.inviteURL(context.Background(), "t1", "tok"), "http://cairohome.localhost:5711/accept-invite?token=tok"; got != want {
		t.Errorf("dev: %q, want %q", got, want)
	}
	prod := (&DefaultService{appBase: "https://app.erpescape.com"}).WithWorkspaceAddresses(lookup, "https://app.erpescape.com", "erpescape.com")
	if got, want := prod.inviteURL(context.Background(), "t1", "tok"), "https://cairohome.erpescape.com/accept-invite?token=tok"; got != want {
		t.Errorf("prod: %q, want %q", got, want)
	}
	// A tenant without a workspace address falls back to the app address.
	if got, want := prod.inviteURL(context.Background(), "t2", "tok"), "https://app.erpescape.com/accept-invite?token=tok"; got != want {
		t.Errorf("no host: %q, want %q", got, want)
	}
}

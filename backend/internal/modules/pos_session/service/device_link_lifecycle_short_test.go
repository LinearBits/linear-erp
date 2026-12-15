package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

func TestDeviceLinkStatus_TenantIsolationAndLifecycle(t *testing.T) {
	svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := context.Background()
	claimedAt := time.Now().UTC().Truncate(time.Second)
	for _, tt := range []struct {
		name   string
		link   types.PendingLink
		status types.DeviceLinkStatus
	}{
		{name: "pending", link: types.PendingLink{ExpiresAt: time.Now().Add(time.Minute)}, status: types.DeviceLinkStatusPending},
		{name: "expired", link: types.PendingLink{ExpiresAt: time.Now().Add(-time.Minute)}, status: types.DeviceLinkStatusExpired},
		{name: "claimed", link: types.PendingLink{Claimed: true, ClaimedBy: "device-1", ClaimedAt: claimedAt.Format(time.RFC3339)}, status: types.DeviceLinkStatusClaimed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			link := tt.link
			link.LinkID, link.TenantID, link.RegisterID, link.PairingToken = tt.name, testTenantID, "reg-1", "token-"+tt.name
			if err := svc.linkStore.Put(ctx, &link, time.Hour); err != nil {
				t.Fatal(err)
			}
			got, err := svc.GetDeviceLinkStatus(ctx, testTenantID, link.LinkID)
			if err != nil || got.Status != tt.status || got.RegisterID != link.RegisterID || got.ExpiresAt != link.ExpiresAt.UnixMilli() {
				t.Fatalf("link lifecycle mismatch: %+v, %v", got, err)
			}
			if link.Claimed && (got.DeviceID != "device-1" || got.ClaimedAt != claimedAt.UnixMilli()) {
				t.Fatalf("claimed link lost terminal confirmation: %+v", got)
			}
			foreign, err := svc.GetDeviceLinkStatus(ctx, otherTenantID, link.LinkID)
			if err != nil || foreign.Status != types.DeviceLinkStatusUnknown || foreign.DeviceID != "" || foreign.RegisterID != "" || foreign.ExpiresAt != 0 {
				t.Fatalf("another tenant learned pairing details: %+v, %v", foreign, err)
			}
		})
	}
	missing, err := svc.GetDeviceLinkStatus(ctx, testTenantID, "missing")
	if err != nil || missing.Status != types.DeviceLinkStatusUnknown {
		t.Fatalf("missing link status: %+v, %v", missing, err)
	}
	for _, scope := range [][2]string{{"", "link"}, {testTenantID, " "}} {
		if _, err := svc.GetDeviceLinkStatus(ctx, scope[0], scope[1]); err == nil {
			t.Fatal("status accepted a missing tenant or link")
		}
	}
}

func TestRevokeDeviceLink_RejectsForeignTenantAndRemovesEveryCredential(t *testing.T) {
	svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := context.Background()
	link := types.PendingLink{
		LinkID: "link-1", TenantID: testTenantID, CompanyID: testCompanyID, RegisterID: "reg-1",
		PairingToken: "full-token", NumericCode: "123456", ExpiresAt: time.Now().Add(time.Minute),
	}
	if err := svc.linkStore.Put(ctx, &link, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeDeviceLink(ctx, otherTenantID, types.DeviceLinkRevokeRequest{LinkID: link.LinkID}); err == nil {
		t.Fatal("foreign tenant revoked the link")
	}
	if got, err := svc.linkStore.LookupByLinkID(ctx, link.LinkID); err != nil || got == nil {
		t.Fatal("foreign revoke destroyed the authorized tenant's link")
	}
	if err := svc.RevokeDeviceLink(ctx, testTenantID, types.DeviceLinkRevokeRequest{LinkID: link.LinkID}); err != nil {
		t.Fatal(err)
	}
	for _, credential := range []string{link.PairingToken, link.NumericCode} {
		if _, err := svc.linkStore.AtomicClaim(ctx, credential, 3); err == nil {
			t.Fatal("revoked link remained claimable")
		}
	}
	if got, err := svc.linkStore.LookupByLinkID(ctx, link.LinkID); err != nil || got != nil {
		t.Fatalf("revoked link retained status metadata: %+v, %v", got, err)
	}
	for _, req := range []struct{ tenantID, linkID string }{
		{testTenantID, link.LinkID}, {"", link.LinkID}, {testTenantID, " "},
	} {
		if err := svc.RevokeDeviceLink(ctx, req.tenantID, types.DeviceLinkRevokeRequest{LinkID: req.linkID}); err == nil {
			t.Fatal("revoke accepted a missing or already removed link")
		}
	}
}

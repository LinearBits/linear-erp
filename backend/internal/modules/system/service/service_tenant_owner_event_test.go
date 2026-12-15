package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type recordingOutboxWriter struct{ got []events.Event }

func (o *recordingOutboxWriter) Enqueue(_ context.Context, e events.Event) error {
	o.got = append(o.got, e)
	return nil
}

// The owner's user.created cannot be delivered at signup (no workspace yet);
// provisioning enqueues it for the new tenant, in the same transaction.
func TestProvisionTenantPublishesTheOwnersUserCreated(t *testing.T) {
	repo := &provisioningSystemRepo{}
	svc, _ := provisioningService(repo)
	out := &recordingOutboxWriter{}
	svc.outbox = out

	res, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest())
	if err != nil {
		t.Fatalf("ProvisionTenant: %v", err)
	}
	var created *events.Event
	for i := range out.got {
		if out.got[i].Type == events.UserCreated {
			created = &out.got[i]
		}
	}
	if created == nil {
		t.Fatalf("user.created not enqueued: %+v", out.got)
	}
	if created.TenantID != res.TenantID || created.CompanyID != res.CompanyID || created.EntityID != "signup-user" {
		t.Fatalf("user.created = %+v, want the new workspace and the owner", *created)
	}
}

// A platform operator provisioning a workspace does not join it: the owner
// it names does.
func TestProvisionTenantByOperatorPublishesNoUserCreated(t *testing.T) {
	repo := &provisioningSystemRepo{}
	svc, _ := provisioningService(repo)
	out := &recordingOutboxWriter{}
	svc.outbox = out

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "operator", Role: "platform_admin"})
	req := shopRequest()
	req.OwnerEmail = "owner@example.com"
	if _, err := svc.ProvisionTenant(ctx, req); err != nil {
		t.Fatalf("ProvisionTenant: %v", err)
	}
	for _, e := range out.got {
		if e.Type == events.UserCreated && e.EntityID != "owner-of-owner@example.com" {
			t.Fatalf("user.created enqueued for someone other than the owner: %+v", e)
		}
	}
}

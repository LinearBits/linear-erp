package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInteractionGenericWriteIsRefused(t *testing.T) {
	svc := NewService(notesDeps(testutil.NewMockEntityRepository(), onlyCustomers{}, map[string]any{"id": "c1"}))
	ctx := testutil.AdminContext(t)
	if _, err := svc.Interactions().Create(ctx, map[string]any{
		"entity_type": "customer", "entity_id": "c1", "channel": "note", "body": "hi",
	}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Interactions().Update(ctx, "i1", map[string]any{"body": "changed"}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Interactions().Delete(ctx, "i1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
		EntityType: "customer", EntityID: "c1", Channel: "fax", Body: "hi",
	}); err == nil {
		t.Fatal("an unknown channel must be refused")
	}
	if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
		EntityType: "customer", EntityID: "c1", Channel: "in_person", Body: "hi",
	}); err == nil {
		t.Fatal("a channel absent from the database contract must be refused")
	}
	if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
		EntityType: "contact", EntityID: "c1", Channel: "note", Body: "hi",
	}); err == nil {
		t.Fatal("a subject without a target table must be refused")
	}
	out, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
		EntityType: "customer", EntityID: "c1", Channel: "note", Direction: "internal", Body: "hi",
	})
	if err != nil || out == nil || !out.Success {
		t.Fatalf("logInteraction out=%+v err=%v", out, err)
	}
	for _, channel := range []string{"visit", "meeting", "support", "other"} {
		if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
			EntityType: "customer", EntityID: "c1", Channel: channel, Body: "hi",
		}); err != nil {
			t.Fatalf("database-supported channel %q was refused: %v", channel, err)
		}
	}
}

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

func TestRestoreClaimDoesNotReopenLaterClaim(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()
	store := NewRedisLinkStore(rdb)
	link := &types.PendingLink{
		LinkID: "link-1", PairingToken: "token-1", NumericCode: "12345678",
		ExpiresAt: time.Now().Add(time.Minute),
	}
	if err := store.Put(ctx, link, time.Minute); err != nil {
		t.Fatal(err)
	}
	first, err := store.AtomicClaim(ctx, link.NumericCode, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RestoreClaim(ctx, first); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	second, err := store.AtomicClaim(ctx, link.PairingToken, 8)
	if err != nil {
		t.Fatalf("restored code cannot be claimed: %v", err)
	}
	if err := store.RestoreClaim(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AtomicClaim(ctx, link.NumericCode, 8); err == nil {
		t.Fatal("stale recovery reopened a later claim")
	}
	second.ClaimedBy = "device-1"
	if err := store.UpdateAfterClaim(ctx, second, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := store.RestoreClaim(ctx, second); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AtomicClaim(ctx, link.PairingToken, 8); err == nil {
		t.Fatal("completed pairing was reopened")
	}
}

func TestAtomicClaimRecreatedAliasKeepsExpiry(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()
	store := NewRedisLinkStore(rdb)
	link := &types.PendingLink{LinkID: "link-2", PairingToken: "token-2", NumericCode: "87654321", ExpiresAt: time.Now().Add(time.Minute)}
	if err := store.Put(ctx, link, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, linkNumericKey(link.NumericCode)).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AtomicClaim(ctx, link.PairingToken, 8); err != nil {
		t.Fatal(err)
	}
	if ttl := rdb.TTL(ctx, linkNumericKey(link.NumericCode)).Val(); ttl <= 0 {
		t.Fatalf("recreated numeric alias has no expiry: %v", ttl)
	}
}

// Numeric codes share one key space across tenants: a second link never takes
// over a live code, and removing a link leaves a code another link holds.
func TestNumericCodeIsNotOverwrittenOrFreedByAnotherLink(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()
	store := NewRedisLinkStore(rdb)
	a := &types.PendingLink{LinkID: "link-a", TenantID: "tenant-a", PairingToken: "token-a", NumericCode: "11112222"}
	b := &types.PendingLink{LinkID: "link-b", TenantID: "tenant-b", PairingToken: "token-b", NumericCode: "11112222"}
	if err := store.Put(ctx, a, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, b, time.Minute); !errors.Is(err, ErrNumericCodeInUse) {
		t.Fatalf("second link on a live code: err = %v, want ErrNumericCodeInUse", err)
	}
	if _, err := store.RemoveLink(ctx, b); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.AtomicClaim(ctx, "11112222", 8)
	if err != nil || claimed.TenantID != "tenant-a" {
		t.Fatalf("claim of the code = %+v, %v; want tenant-a's link", claimed, err)
	}
}

func TestRemoveUnclaimedByLinkID_RejectsClaimedAndForeignTenant(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()
	store := NewRedisLinkStore(rdb)

	link := &types.PendingLink{
		LinkID:       "link-revoke-1",
		TenantID:     "tenant-a",
		PairingToken: "tok-revoke-1",
		NumericCode:  "22223333",
		ExpiresAt:    time.Now().Add(time.Minute),
	}
	if err := store.Put(ctx, link, time.Minute); err != nil {
		t.Fatal(err)
	}
	if found, err := store.RemoveUnclaimedByLinkID(ctx, "tenant-b", link.LinkID); err != nil || found {
		t.Fatalf("foreign tenant revoke = (%v, %v), want (false, nil)", found, err)
	}
	if _, err := store.AtomicClaim(ctx, link.NumericCode, 5); err != nil {
		t.Fatal(err)
	}
	if found, err := store.RemoveUnclaimedByLinkID(ctx, "tenant-a", link.LinkID); !errors.Is(err, ErrLinkAlreadyClaimed) || found {
		t.Fatalf("claimed revoke = (%v, %v), want (false, ErrLinkAlreadyClaimed)", found, err)
	}
}

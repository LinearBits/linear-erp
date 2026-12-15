package authcore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func refreshStores(t *testing.T) map[string]RefreshTokenStore {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return map[string]RefreshTokenStore{
		"redis":  NewRedisRefreshTokenStore(rdb),
		"memory": NewMemoryRefreshTokenStore(),
	}
}

func refreshRecord(family string) RefreshTokenRecord {
	now := time.Now()
	return RefreshTokenRecord{
		FamilyID: family, UserID: "u1", TenantID: "t1",
		FamilyStartedAt: now, ExpiresAt: now.Add(time.Hour),
	}
}

func TestRefreshStoreRotation(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if err := store.Store(ctx, "parent", refreshRecord("f1")); err != nil {
				t.Fatal(err)
			}
			rec, err := store.Get(ctx, "parent")
			if err != nil || rec == nil || rec.FamilyID != "f1" || rec.UsedAt != nil {
				t.Fatalf("Get = %+v, %v", rec, err)
			}
			if _, err := store.Claim(ctx, "parent"); err != nil {
				t.Fatalf("first claim: %v", err)
			}
			if succ, err := store.Claim(ctx, "parent"); !errors.Is(err, ErrRefreshTokenUsed) || succ != "" {
				t.Fatalf("second claim before a successor = %q, %v", succ, err)
			}
			if err := store.SetSuccessor(ctx, "parent", "child", time.Minute); err != nil {
				t.Fatal(err)
			}
			if succ, err := store.Claim(ctx, "parent"); !errors.Is(err, ErrRefreshTokenUsed) || succ != "child" {
				t.Fatalf("claim after rotation = %q, %v; want the successor", succ, err)
			}
			if _, err := store.Claim(ctx, "unknown"); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("unknown token: %v", err)
			}
		})
	}
}

// A refresh that fails after its claim (a database error while resolving the
// user) must not leave the token used with no successor: the retry would be
// taken for reuse and the whole session family revoked.
func TestRefreshStoreReleaseUndoesAClaimWithoutASuccessor(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if err := store.Store(ctx, "parent", refreshRecord("f1")); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Claim(ctx, "parent"); err != nil {
				t.Fatalf("claim: %v", err)
			}
			if err := store.Release(ctx, "parent"); err != nil {
				t.Fatalf("release: %v", err)
			}
			if rec, err := store.Get(ctx, "parent"); err != nil || rec == nil || rec.UsedAt != nil {
				t.Fatalf("after release Get = %+v, %v; want an unused token", rec, err)
			}
			if _, err := store.Claim(ctx, "parent"); err != nil {
				t.Fatalf("claim after release: %v", err)
			}

			// Once a successor exists the rotation happened: the token stays used.
			if err := store.SetSuccessor(ctx, "parent", "child", time.Minute); err != nil {
				t.Fatal(err)
			}
			if err := store.Release(ctx, "parent"); err != nil {
				t.Fatalf("release after rotation: %v", err)
			}
			if succ, err := store.Claim(ctx, "parent"); !errors.Is(err, ErrRefreshTokenUsed) || succ != "child" {
				t.Fatalf("claim of a rotated token after release = %q, %v; want the successor", succ, err)
			}
			if err := store.Release(ctx, "unknown"); err != nil {
				t.Fatalf("release of an unknown token: %v", err)
			}
			if rec, err := store.Get(ctx, "unknown"); err != nil || rec != nil {
				t.Fatalf("release created a token: %+v, %v", rec, err)
			}
		})
	}
}

func TestRefreshStoreRevokedFamilyStaysRevoked(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if err := store.Store(ctx, "a", refreshRecord("f2")); err != nil {
				t.Fatal(err)
			}
			if err := store.RevokeFamily(ctx, "f2"); err != nil {
				t.Fatal(err)
			}
			if rec, _ := store.Get(ctx, "a"); rec != nil {
				t.Fatal("a revoked family's token must not be found")
			}
			// A rotation racing the revocation cannot add a live token.
			if err := store.Store(ctx, "b", refreshRecord("f2")); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("store into a revoked family: %v", err)
			}
		})
	}
}

func TestRefreshStoreRevokeUser(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			_ = store.Store(ctx, "x", refreshRecord("f3"))
			_ = store.Store(ctx, "y", refreshRecord("f4"))
			if err := store.RevokeUser(ctx, "u1"); err != nil {
				t.Fatal(err)
			}
			for _, tok := range []string{"x", "y"} {
				if rec, _ := store.Get(ctx, tok); rec != nil {
					t.Fatalf("token %s survived RevokeUser", tok)
				}
			}
		})
	}
}

func TestRefreshStoreRevokeUserReachesSessionsOutlivingAShortToken(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewRedisRefreshTokenStore(rdb)
	ctx := context.Background()

	long := refreshRecord("f-long")
	long.ExpiresAt = time.Now().Add(7 * 24 * time.Hour)
	if err := store.Store(ctx, "long", long); err != nil {
		t.Fatal(err)
	}
	short := refreshRecord("f-short")
	short.ExpiresAt = time.Now().Add(time.Minute)
	if err := store.Store(ctx, "short", short); err != nil {
		t.Fatal(err)
	}

	mr.FastForward(2 * time.Minute)
	if err := store.RevokeUser(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if rec, _ := store.Get(ctx, "long"); rec != nil {
		t.Fatal("a session outliving another session's short token survived RevokeUser")
	}
}

func TestRefreshStoreFamilyActive(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if active, _ := store.FamilyActive(ctx, "f5"); active {
				t.Fatal("an unknown family is not active")
			}
			if err := store.Store(ctx, "p", refreshRecord("f5")); err != nil {
				t.Fatal(err)
			}
			if active, err := store.FamilyActive(ctx, "f5"); err != nil || !active {
				t.Fatalf("stored family active=%v err=%v", active, err)
			}
			if err := store.RevokeFamily(ctx, "f5"); err != nil {
				t.Fatal(err)
			}
			if active, _ := store.FamilyActive(ctx, "f5"); active {
				t.Fatal("a revoked family is still active")
			}
		})
	}
}

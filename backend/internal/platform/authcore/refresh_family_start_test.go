package authcore

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A token minted into a running family (company or role switch) keeps the
// family's sign-in time, so switching cannot restart the absolute lifetime.
func TestRefreshStoreCarriesFamilyStart(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Now()
			signIn := now.Add(-RefreshSessionMaxLifetime + time.Hour)
			if err := store.Store(ctx, "login", RefreshTokenRecord{
				FamilyID: "fam", UserID: "u1", TenantID: "t1",
				FamilyStartedAt: signIn, ExpiresAt: now.Add(30 * time.Minute),
			}); err != nil {
				t.Fatal(err)
			}
			if err := store.Store(ctx, "switch", RefreshTokenRecord{
				FamilyID: "fam", UserID: "u1", TenantID: "t1", CompanyID: "c2",
				FamilyStartedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour),
			}); err != nil {
				t.Fatal(err)
			}
			rec, err := store.Get(ctx, "switch")
			if err != nil || rec == nil {
				t.Fatalf("Get = %+v, %v", rec, err)
			}
			if rec.FamilyStartedAt.Unix() != signIn.Unix() {
				t.Fatalf("family start = %v, want the sign-in %v", rec.FamilyStartedAt, signIn)
			}
			if limit := signIn.Add(RefreshSessionMaxLifetime); rec.ExpiresAt.After(limit.Add(time.Second)) {
				t.Fatalf("expiry %v outlives the family's lifetime %v", rec.ExpiresAt, limit)
			}
		})
	}
}

func TestRefreshStoreRefusesTokenPastFamilyLifetime(t *testing.T) {
	for name, store := range refreshStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Now()
			old := now.Add(-RefreshSessionMaxLifetime - time.Hour)
			// A family whose sign-in is past the lifetime (still known from
			// a token stored before the lifetime ran out).
			switch st := store.(type) {
			case *RedisRefreshTokenStore:
				if err := st.client.Set(ctx, refreshFamilyStartPrefix+"old", old.Unix(), time.Hour).Err(); err != nil {
					t.Fatal(err)
				}
			case *MemoryRefreshTokenStore:
				st.tokens["seed"] = &RefreshTokenRecord{FamilyID: "old", FamilyStartedAt: old, ExpiresAt: now.Add(time.Minute)}
				addToSet(st.families, "old", "seed")
			}
			err := store.Store(ctx, "switch", RefreshTokenRecord{
				FamilyID: "old", UserID: "u1", TenantID: "t1",
				FamilyStartedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour),
			})
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Store past the family lifetime = %v, want ErrInvalidToken", err)
			}
		})
	}
}

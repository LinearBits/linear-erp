package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestRefreshLostResponseRecoversWithinGraceAndRejectsReplay(t *testing.T) {
	ctx := context.Background()
	user := &types.User{ID: "user-1", TenantID: "tenant-1", Email: "u@example.com", Status: "active"}
	repo := &stubUserRepo{usersByID: map[string]*types.User{user.ID: user}, rolesByUserID: map[string]string{user.ID: "manager"}}
	store := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
		"parent": {FamilyID: "lost-response-family", UserID: user.ID, TenantID: user.TenantID},
	})
	svc := NewServices(testDeps(newStubEntityRepo(), repo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)), repo, WithRefreshStore(store))
	first, err := svc.Session.RefreshWithToken(ctx, "parent", user.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := svc.Session.RefreshWithToken(ctx, "parent", user.TenantID)
	if err != nil || retry.RefreshToken != first.RefreshToken {
		t.Fatalf("lost-response retry must recover the same successor: result=%+v error=%v", retry, err)
	}
	if len(store.revokedFamilies) != 0 {
		t.Fatal("bounded response recovery revoked the family")
	}
	store.usedAge = 31 * time.Second
	if rec, err := store.Get(ctx, "parent"); err != nil || rec == nil {
		t.Fatalf("a consumed token remains identifiable after grace: record=%+v error=%v", rec, err)
	}
	if _, err := svc.Session.RefreshWithToken(ctx, "parent", user.TenantID); !errors.Is(err, types.ErrRefreshReuse) {
		t.Fatalf("late replay must be classified as reuse, got %v", err)
	}
	if rec, err := store.Get(ctx, first.RefreshToken); err != nil || rec != nil {
		t.Fatalf("late replay must revoke the successor: record=%+v error=%v", rec, err)
	}
}

func TestConcurrentRefreshesReturnOneSuccessor(t *testing.T) {
	ctx := context.Background()
	user := &types.User{ID: "user-1", TenantID: "tenant-1", Email: "u@example.com", Status: "active"}
	repo := &stubUserRepo{usersByID: map[string]*types.User{user.ID: user}, rolesByUserID: map[string]string{user.ID: "manager"}}
	store := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
		"parent": {FamilyID: "concurrent-family", UserID: user.ID, TenantID: user.TenantID},
	})
	svc := NewServices(testDeps(newStubEntityRepo(), repo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)), repo, WithRefreshStore(store))
	type result struct {
		token string
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, 16)
	for i := 0; i < cap(results); i++ {
		go func() {
			<-start
			res, err := svc.Session.RefreshWithToken(ctx, "parent", user.TenantID)
			if err != nil {
				results <- result{err: err}
				return
			}
			results <- result{token: res.RefreshToken}
		}()
	}
	close(start)
	var successor string
	for i := 0; i < cap(results); i++ {
		res := <-results
		if res.err != nil || res.token == "" {
			t.Fatalf("concurrent refresh failed: %v", res.err)
		}
		if successor == "" {
			successor = res.token
		} else if res.token != successor {
			t.Fatal("concurrent requests forked the token family")
		}
	}
}

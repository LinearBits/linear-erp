package mfa

import (
	"sync"
	"testing"
)

// Two sign-ins that read the settings before either spent its code must not
// write a list that puts the other's code back.
func TestRecoveryCodes_StaleReadDoesNotRestoreSpentCode(t *testing.T) {
	svc, user, ctx, _, codes := enrolled(t)
	stale, err := svc.loadSettings(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if !svc.consumeRecoveryCode(ctx, user, "", stale, codes[0]) {
		t.Fatal("first code must sign in")
	}
	if !svc.consumeRecoveryCode(ctx, user, "", stale, codes[1]) {
		t.Fatal("second code must sign in")
	}
	after, _ := svc.loadSettings(ctx, user)
	if got := len(storedRecoveryHashes(after)); got != recoveryCodeCount-2 {
		t.Fatalf("remaining = %d, want %d", got, recoveryCodeCount-2)
	}
	for _, used := range codes[:2] {
		if _, matched := remainingAfterUse(after, user.ID, used); matched {
			t.Fatalf("spent code %q is back in the stored list", used)
		}
	}
	if !twoFactorOn(after) || svc.storedSecret(ctx, user.ID, after, keyTOTPSecret) == "" {
		t.Fatal("spending a recovery code must leave the authenticator in place")
	}
}

func TestRecoveryCodes_ConcurrentDifferentCodesEachSpentOnce(t *testing.T) {
	svc, user, ctx, _, codes := enrolled(t)
	stale, err := svc.loadSettings(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]bool, len(codes))
	for i, c := range codes {
		wg.Add(1)
		go func(i int, c string) {
			defer wg.Done()
			results[i] = svc.consumeRecoveryCode(ctx, user, "", stale, c)
		}(i, c)
	}
	wg.Wait()
	for i, ok := range results {
		if !ok {
			t.Fatalf("code %d was refused", i)
		}
	}
	after, _ := svc.loadSettings(ctx, user)
	if got := len(storedRecoveryHashes(after)); got != 0 {
		t.Fatalf("%d spent codes are back in the stored list", got)
	}
}

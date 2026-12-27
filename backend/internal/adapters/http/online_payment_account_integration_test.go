//go:build integration

package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const otherStripeKey = "sk_test_51FakeOtherKeyForTestsOnly1111"

func (f *payFlow) knowKey(key string) {
	f.stripe.mu.Lock()
	defer f.stripe.mu.Unlock()
	f.stripe.keys[key] = true
}

func (f *payFlow) saveAccount(change map[string]any) (int, map[string]any) {
	return f.call(f.admin(f.shop), "saveOnlinePayments", change)
}

func (f *payFlow) account() map[string]any {
	f.t.Helper()
	code, out := f.call(f.admin(f.shop), "getOnlinePayments", nil)
	require.Equal(f.t, http.StatusOK, code, out)
	account, _ := out["account"].(map[string]any)
	return account
}

// Trying a key takes seconds: what another person saves in them stays.
func TestOnlinePayment_TwoPeopleChangeTheAccount(t *testing.T) {
	f := newPayFlow(t)
	secret := "whsec_" + strings.Repeat("N", 24)
	f.stripe.onVerify = func() {
		code, out := f.saveAccount(map[string]any{"pay_invoices": false, "webhook_secret": secret})
		require.Equal(t, http.StatusOK, code, out)
	}
	code, out := f.saveAccount(map[string]any{"secret_key": f.shop.key})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, false, f.account()["pay_invoices"], "saving a key switched payments back on")
	code, out = f.saveAccount(map[string]any{"pay_invoices": true})
	require.Equal(t, http.StatusOK, code, out)
	session := f.start(f.linkOf(f.shop, f.bill(f.shop, "sent")))
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, secret, f.stripe.event("checkout.session.expired", session)), "the newer signing secret was lost")

	f.knowKey(otherStripeKey)
	f.stripe.onVerify = func() {
		code, out := f.saveAccount(map[string]any{"secret_key": otherStripeKey})
		require.Equal(t, http.StatusOK, code, out)
	}
	code, out = f.saveAccount(map[string]any{"secret_key": f.shop.key})
	require.Equal(t, http.StatusConflict, code, out)
	require.Equal(t, "1111", f.account()["key_hint"])

	f.stripe.onVerify = func() {
		code, out := f.call(f.admin(f.shop), "removeOnlinePayments", nil)
		require.Equal(t, http.StatusOK, code, out)
	}
	code, out = f.saveAccount(map[string]any{"secret_key": f.shop.key})
	require.Equal(t, http.StatusConflict, code, out)
	require.Nil(t, f.account(), "a disconnected account came back")
}

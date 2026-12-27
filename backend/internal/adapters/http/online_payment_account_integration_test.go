//go:build integration

package http_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

// waitsFor returns once a statement waits for a lock of tx.
func (f *payFlow) waitsFor(tx pgx.Tx) {
	f.t.Helper()
	var pid int
	require.NoError(f.t, tx.QueryRow(f.ctx, `SELECT pg_backend_pid()`).Scan(&pid))
	require.Eventually(f.t, func() bool {
		var waiting bool
		err := f.owner.QueryRow(f.ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting)
		return err == nil && waiting
	}, 10*time.Second, 5*time.Millisecond)
}

// A payment page is never left on an account that is not connected any more:
// nobody would hear of the money.
func TestOnlinePayment_NoPageOutlivesItsAccount(t *testing.T) {
	type answer struct {
		code int
		body any
	}
	for name, change := range map[string]func(*payFlow) (int, map[string]any){
		"another key": func(f *payFlow) (int, map[string]any) {
			return f.saveAccount(map[string]any{"secret_key": otherStripeKey})
		},
		"disconnected": func(f *payFlow) (int, map[string]any) {
			return f.call(f.admin(f.shop), "removeOnlinePayments", nil)
		},
	} {
		t.Run(name+" while a page is opened", func(t *testing.T) {
			f := newPayFlow(t)
			f.knowKey(otherStripeKey)
			invoice := f.bill(f.shop, "sent")
			token := f.linkOf(f.shop, invoice)
			// Holds the change where it has closed what was open.
			tx, err := f.owner.Begin(f.ctx)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback(f.ctx) }()
			_, err = tx.Exec(f.ctx, `SELECT 1 FROM online_payment_accounts WHERE company_id = $1 FOR SHARE`, f.shop.company)
			require.NoError(t, err)
			done := make(chan answer, 1)
			go func() {
				code, out := change(f)
				done <- answer{code, out}
			}()
			f.waitsFor(tx)
			session := f.start(token)
			require.NoError(t, tx.Rollback(f.ctx))
			got := <-done
			require.Equal(t, http.StatusOK, got.code, got.body)
			require.Equal(t, "expired", f.stripe.get(session).status, "the page can still be paid")
			require.Equal(t, "expired", f.attempts(f.shop, invoice)[0].status)
		})

		t.Run(name+" before the page is asked for", func(t *testing.T) {
			f := newPayFlow(t)
			f.knowKey(otherStripeKey)
			token := f.linkOf(f.shop, f.bill(f.shop, "sent"))
			// Holds the payer where the old account was read.
			tx, err := f.owner.Begin(f.ctx)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback(f.ctx) }()
			_, err = tx.Exec(f.ctx, `LOCK TABLE online_payment_attempts IN SHARE ROW EXCLUSIVE MODE`)
			require.NoError(t, err)
			done := make(chan answer, 1)
			go func() {
				code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
				done <- answer{code, raw}
			}()
			f.waitsFor(tx)
			code, out := change(f)
			require.Equal(t, http.StatusOK, code, out)
			require.NoError(t, tx.Rollback(f.ctx))
			got := <-done
			require.Equal(t, http.StatusConflict, got.code, got.body)
			for _, id := range f.stripe.order {
				require.Equal(t, "expired", f.stripe.get(id).status, "the page can still be paid")
			}
		})
	}
}

// A signing secret belongs to one Stripe account. With a key of another one
// every message would be refused, so it has to be pasted again.
func TestOnlinePayment_KeyOfAnotherAccountNeedsItsOwnSecret(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	session := f.start(f.linkOf(f.shop, invoice))
	f.stripe.pay(session)
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
	state := func() []any {
		account := f.account()
		return []any{account["key_hint"], account["webhook_secret_set"], account["pay_invoices"]}
	}

	rolled := "sk_test_51FakeAKeyForTestsRolled2222"
	f.knowKey(rolled)
	f.stripe.sameAs[rolled] = f.shop.key
	code, out := f.saveAccount(map[string]any{"secret_key": rolled})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, []any{"2222", true, true}, state(), "a new key of the same account")

	f.start(f.linkOf(f.shop, f.bill(f.shop, "sent")))
	f.knowKey(otherStripeKey)
	code, out = f.saveAccount(map[string]any{"secret_key": otherStripeKey})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, []any{"1111", false, false}, state(), "a key of another account")

	// Its own secret with it is kept. Nothing was opened on this account yet,
	// so nothing shows that the next key is of the same one.
	secret := "whsec_" + strings.Repeat("B", 24)
	code, out = f.saveAccount(map[string]any{"secret_key": otherStripeKey, "webhook_secret": secret, "pay_invoices": true})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, []any{"1111", true, true}, state())
	code, out = f.saveAccount(map[string]any{"secret_key": rolled})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, []any{"2222", false, false}, state(), "the last page was opened on the account before")
}

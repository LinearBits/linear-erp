//go:build integration

package http_test

import (
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
)

func TestTextRepliesNeedTwiliosSignature(t *testing.T) {
	w := newCommsWorld(t)
	w.textAccount(false)
	sid, token := "AC"+strings.Repeat("a", 32), "0123456789abcdef0123456789abcdef"
	scope := w.scope(itCommsUserID)
	account, err := w.deps.CompanyText.Get(scope)
	if err != nil || account == nil {
		t.Fatalf("account = %v, %v", account, err)
	}
	const public = "https://shop.example.com/api/v1/public"
	if !strings.HasPrefix(account.ReplyURL, public+"/text-replies/") {
		t.Fatalf("replies address = %s", account.ReplyURL)
	}
	router := chi.NewRouter()
	systemservice.MountTextReplies(router, w.deps)
	post := func(address, signedWith string, form neturl.Values) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, strings.TrimPrefix(address, public), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signedWith != "" {
			req.Header.Set("X-Twilio-Signature", sms.Signature(signedWith, address, form))
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK && !strings.Contains(rec.Body.String(), "<Response></Response>") {
			t.Fatalf("answer = %s", rec.Body)
		}
		return rec.Code
	}
	stopped := func() bool {
		t.Helper()
		is, err := w.deps.CompanyText.Stopped(scope, monaPhone)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	stop := neturl.Values{"AccountSid": {sid}, "From": {monaPhone}, "To": {"+201000000001"}, "Body": {" stop "}}

	for name, code := range map[string]int{
		"unsigned":               post(account.ReplyURL, "", stop),
		"another token":          post(account.ReplyURL, "ffffffffffffffffffffffffffffffff", stop),
		"an unknown address":     post(public+"/text-replies/"+strings.Repeat("a", 32), token, stop),
		"another Twilio account": post(account.ReplyURL, token, neturl.Values{"AccountSid": {"AC" + strings.Repeat("b", 32)}, "From": {monaPhone}, "Body": {"STOP"}}),
	} {
		if code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, code)
		}
	}
	if stopped() {
		t.Fatal("a request Twilio did not sign stopped the texts")
	}

	if code := post(account.ReplyURL, token, stop); code != http.StatusOK || !stopped() {
		t.Fatalf("STOP: %d, stopped %v", code, stopped())
	}
	if code := post(account.ReplyURL, token, neturl.Values{"AccountSid": {sid}, "From": {monaPhone}, "Body": {"Thanks!"}}); code != http.StatusOK || !stopped() {
		t.Fatalf("another answer: %d, stopped %v", code, stopped())
	}
	if code := post(account.ReplyURL, token, neturl.Values{"AccountSid": {sid}, "From": {monaPhone}, "Body": {"hi"}, "OptOutType": {"START"}}); code != http.StatusOK || stopped() {
		t.Fatalf("START: %d, stopped %v", code, stopped())
	}
}

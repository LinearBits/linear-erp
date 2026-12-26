package online

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
)

func TestOrderText(t *testing.T) {
	link := "https://shop.example.com/erp/order/status#" + strings.Repeat("k", 43)
	for _, tc := range []struct {
		kind, orderType, ready, link, hint, want string
		payBack                                  bool
	}{
		{msgAccepted, possettings.OrderTakeaway, "18:45", link, sms.StopHint, "Nile Cafe: Order WEB-000012 is accepted. Ready about 18:45. Follow it: " + link, false},
		{msgAccepted, possettings.OrderTakeaway, "", "", sms.StopHint, "Nile Cafe: Order WEB-000012 is accepted. Reply STOP to opt out.", false},
		{msgReady, possettings.OrderTakeaway, "", link, "", "Nile Cafe: Order WEB-000012 is ready to collect. Details: " + link, false},
		{msgReady, possettings.OrderDelivery, "", link, "", "Nile Cafe: Order WEB-000012 is on its way. Details: " + link, false},
		{msgDeclined, possettings.OrderDelivery, "", link, sms.StopHint, "Nile Cafe: Sorry, we cannot make order WEB-000012. Details: " + link, false},
		{msgDeclined, possettings.OrderDelivery, "", "", "", "Nile Cafe: Sorry, we cannot make order WEB-000012. Your payment is going back to your card.", true},
		{msgPayBack, possettings.OrderTakeaway, "", "", "", "Nile Cafe: Order WEB-000012 is called off. Your payment is going back to your card.", true},
	} {
		got := orderText(tc.kind, "Nile Cafe", "WEB-000012", tc.orderType, tc.ready, tc.link, tc.hint, tc.payBack)
		if got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.kind, got, tc.want)
		}
		if !sms.FitsOne(got) {
			t.Errorf("%s is longer than one message: %d characters", tc.kind, len(got))
		}
	}
}

func TestOrderEmailIsOptionalAndChecked(t *testing.T) {
	for typed, want := range map[string]string{"": "", "  ": "", " nour@example.com ": "nour@example.com"} {
		r := Request{Email: typed}
		if err := r.checkEmail(); err != nil || r.Email != want {
			t.Errorf("%q: %q, %v", typed, r.Email, err)
		}
	}
	for _, typed := range []string{"nour", "nour@", "Nour <nour@example.com>", "a@example.com, b@example.com", "nour@example.com\nBcc: x@example.com"} {
		r := Request{Email: typed}
		if err := r.checkEmail(); err == nil {
			t.Errorf("%q was taken as %q", typed, r.Email)
		}
	}
}

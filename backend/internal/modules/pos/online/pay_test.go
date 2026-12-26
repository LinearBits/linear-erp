package online

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func paidOrder(status string, review bool, paid, sale, due, back float64) *Order {
	o := &Order{Status: status, Number: "WEB-000007"}
	o.Currency = "EGP"
	o.Money = Money{PayOnline: true, Paid: paid, RefundDue: due, Refunded: back, payReview: review, salePaid: sale}
	o.stand()
	return o
}

func TestWhereAPaidOrderStands(t *testing.T) {
	for _, tc := range []struct {
		name, status         string
		review               bool
		paid, sale, due, bck float64
		state                string
		held, owed           float64
	}{
		{"not paid yet", statusNew, false, 0, 0, 0, 0, payAwaiting, 0, 0},
		{"money came and is not in the books", statusNew, true, 0, 0, 0, 0, payChecking, 0, 0},
		{"paid then manually refunded in stripe", statusNew, true, 80, 0, 0, 0, payChecking, 80, 80},
		{"called off before it was paid", statusCancelled, false, 0, 0, 0, 0, payUnpaid, 0, 0},
		{"paid and waiting for the till", statusAccepted, false, 80, 0, 0, 0, payPaid, 80, 80},
		{"paid and rung up", statusCompleted, false, 80, 80, 0, 0, payPaid, 0, 0},
		{"rung up for less: the rest goes back", statusCompleted, false, 80, 50, 30, 0, payRefundDue, 0, 30},
		{"declined, the refund is not made yet", statusDeclined, false, 80, 0, 80, 0, payRefundDue, 0, 80},
		{"declined and refunded", statusDeclined, false, 80, 0, 0, 80, payRefunded, 0, 0},
		{"rung up for less and the rest is back", statusCompleted, false, 80, 50, 0, 30, payPaid, 0, 0},
		{"paid twice after it was called off", statusCancelled, false, 160, 0, 160, 0, payRefundDue, 0, 160},
	} {
		o := paidOrder(tc.status, tc.review, tc.paid, tc.sale, tc.due, tc.bck)
		if o.PayState != tc.state || o.Held != tc.held || o.owedBack() != tc.owed {
			t.Errorf("%s: state %q held %v owed back %v, want %q %v %v", tc.name, o.PayState, o.Held, o.owedBack(), tc.state, tc.held, tc.owed)
		}
	}
	atTheTill := &Order{Status: statusNew}
	atTheTill.stand()
	if atTheTill.PayState != "" || atTheTill.Held != 0 {
		t.Errorf("an order paid at the till has a state: %+v", atTheTill.Money)
	}
}

func TestASaleTakesExactlyWhatIsHeld(t *testing.T) {
	o := paidOrder(statusAccepted, false, 80, 0, 0, 0)
	for _, tc := range []struct {
		name           string
		total, prepaid float64
		want           float64
		refused        bool
	}{
		{"the sale costs what was paid", 80, 80, 80, false},
		{"the sale costs more: the rest is collected", 95, 80, 80, false},
		{"the sale costs less: only that is taken", 50, 50, 50, false},
		{"the till took none of it", 80, 0, 0, true},
		{"the till took part of it", 80, 30, 0, true},
		{"the till took more than is held", 95, 95, 0, true},
		{"the till took more than the sale costs", 50, 80, 0, true},
	} {
		got, err := o.prepaidFor(plugincaps.OnlineOrderSale{Total: tc.total, Prepaid: tc.prepaid})
		if (err != nil) != tc.refused || got != tc.want {
			t.Errorf("%s: %v, %v", tc.name, got, err)
		}
	}
	unpaid := &Order{Status: statusAccepted}
	if got, err := unpaid.prepaidFor(plugincaps.OnlineOrderSale{Total: 80}); err != nil || got != 0 {
		t.Errorf("an order paid at the till: %v, %v", got, err)
	}
	if _, err := unpaid.prepaidFor(plugincaps.OnlineOrderSale{Total: 80, Prepaid: 80}); err == nil {
		t.Error("a sale took money online that nobody paid")
	}
}

func TestAMessageIsOnlySentWhileItIsNews(t *testing.T) {
	for _, tc := range []struct {
		kind, status string
		want         bool
	}{
		{msgReceived, statusNew, true}, {msgReceived, statusCancelled, false},
		{msgDeclined, statusDeclined, true},
		{msgPayBack, statusCancelled, true}, {msgPayBack, statusDeclined, true},
		{msgPayBack, statusNew, false}, {msgPayBack, statusCompleted, false},
	} {
		if got := stillNews(tc.kind, tc.status); got != tc.want {
			t.Errorf("stillNews(%s, %s) = %v", tc.kind, tc.status, got)
		}
	}
}

func TestMoneyThatArrivedIsNeverAskedForAgain(t *testing.T) {
	for status, want := range map[string]bool{
		onlinepay.StatusPaid: true, onlinepay.StatusNeedsReview: true, onlinepay.StatusRefunded: true,
		onlinepay.StatusCreated: false, onlinepay.StatusProcessing: false, onlinepay.StatusExpired: false, onlinepay.StatusFailed: false,
	} {
		if got := tookMoney(&onlinepay.Attempt{Status: status}); got != want {
			t.Errorf("tookMoney(%s) = %v", status, got)
		}
	}
}

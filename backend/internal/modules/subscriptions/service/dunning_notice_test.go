package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
)

func TestDunningNoticeSaysWhatWasDecided(t *testing.T) {
	company := mailqueue.Company{Name: "Corner Gym", Email: "desk@gym.test"}
	unpaid := []unpaidInvoice{{number: "INV-7", due: day("2026-12-01"), left: "USD 49.00"}}
	graced := dunningPolicyResult{usedLogic: true, action: dunningSuspend, graceDays: 7, hasGrace: true, notifyCustomer: true, reason: "We have waited a week"}
	resumed := graced
	resumed.resumeWhenPaid = true
	for name, tc := range map[string]struct {
		notice  dunningNotice
		subject string
		says    []string
		not     []string
	}{
		"a retry only asks for the money": {
			notice:  dunningNotice{answer: answered(dunningRetry, "Our second letter", false), status: subscriptionStatusActive, until: day("2026-12-09")},
			subject: "Payment due for Gold SUB-1",
			says:    []string{"Hello Dana,", "We have not received your payment for Gold SUB-1. Please pay what is listed below.", "INV-7 | 1 Dec 2026 | USD 49.00", "desk@gym.test"},
			not:     []string{"stays active", "Our second letter"},
		},
		"a retry that tells the outcome": {
			notice:  dunningNotice{answer: answered(dunningRetry, "Our second letter", true), status: subscriptionStatusActive, until: day("2026-12-09")},
			subject: "Payment due for Gold SUB-1",
			says:    []string{"Your subscription stays active until 8 Dec 2026.", "Our second letter"},
		},
		"a grace without an end": {
			notice:  dunningNotice{answer: answered(dunningGrace, "", true), status: subscriptionStatusActive},
			subject: "Your payment for Gold SUB-1 is late",
			says:    []string{"Your subscription stays active for now."},
			not:     []string{"Please pay what"},
		},
		"a suspend that is still to come": {
			notice:  dunningNotice{answer: graced, status: subscriptionStatusActive, until: day("2026-12-08")},
			subject: "Your payment for Gold SUB-1 is late",
			says:    []string{"Your subscription is paused on 8 Dec 2026 unless your payment reaches us before then.", "We have waited a week"},
		},
		"overdue": {
			notice:  dunningNotice{answer: answered(dunningGrace, "", true), status: subscriptionStatusOver, until: day("2026-12-08")},
			subject: "Your payment for Gold SUB-1 is late",
			says:    []string{"Your subscription is not renewed until your payment reaches us."},
		},
		"paused": {
			notice:  dunningNotice{answer: graced, status: subscriptionStatusPaused, until: day("2026-12-08")},
			subject: "Gold SUB-1 is paused",
			says:    []string{"Your subscription is paused. It can start again once your payment reaches us.", "We have waited a week"},
		},
		"paused until it is paid": {
			notice:  dunningNotice{answer: resumed, status: subscriptionStatusPaused, until: day("2026-12-08")},
			subject: "Gold SUB-1 is paused",
			says:    []string{"Your subscription is paused. It starts again once your payment reaches us."},
		},
		"cancelled, with a code for a reason": {
			notice:  dunningNotice{answer: answered(dunningCancel, "overdue_30_days", true), status: subscriptionStatusCancelled, until: day("2026-12-01")},
			subject: "Gold SUB-1 is cancelled",
			says:    []string{"Your subscription is cancelled. What is listed below is still to be paid."},
			not:     []string{"overdue_30_days"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.notice.label, tc.notice.customer, tc.notice.invoices = "Gold SUB-1", "Dana", unpaid
			mail, err := tc.notice.mail(company)
			if err != nil {
				t.Fatal(err)
			}
			if mail.Subject != tc.subject || mail.FromName != "Corner Gym" || mail.ReplyTo != "desk@gym.test" {
				t.Errorf("subject %q from %q, answers to %q; want %q", mail.Subject, mail.FromName, mail.ReplyTo, tc.subject)
			}
			for _, words := range tc.says {
				if !strings.Contains(mail.Text, words) {
					t.Errorf("the mail does not say %q:\n%s", words, mail.Text)
				}
			}
			for _, words := range tc.not {
				if strings.Contains(mail.Text, words) {
					t.Errorf("the mail says %q:\n%s", words, mail.Text)
				}
			}
		})
	}
}

package sms

import (
	"context"
	"errors"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

type fakeTwilio struct {
	status int
	body   string
	err    error
	calls  int
	last   *http.Request
	form   neturl.Values
}

func (f *fakeTwilio) Do(_ context.Context, req *http.Request) (*http.Response, error) {
	f.calls++
	f.last = req
	raw, _ := io.ReadAll(req.Body)
	f.form, _ = neturl.ParseQuery(string(raw))
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

var testAccount = Account{SID: "AC123", Token: "tok", Sender: "+15550001111"}

func TestServiceAvailable(t *testing.T) {
	if NewService(Config{}, nil).Available() {
		t.Fatal("expected unavailable with empty config")
	}
	if !NewService(Config{AccountSID: "AC123", AuthToken: "token", FromNumber: "+15551234567"}, nil).Available() {
		t.Fatal("expected available with full config")
	}
}

func TestServiceSendNeedsAnAccountAndARecipient(t *testing.T) {
	if _, err := NewService(Config{}, nil).Send(context.Background(), "+15551234567", "hello"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	twilio := &fakeTwilio{}
	s := NewService(Config{AccountSID: "AC", AuthToken: "t", FromNumber: "+1"}, twilio)
	if _, err := s.Send(context.Background(), "", "hi"); err == nil || twilio.calls != 0 {
		t.Fatalf("an empty recipient went out: err=%v calls=%d", err, twilio.calls)
	}
}

func TestClientSendPostsTheTextToTheAccount(t *testing.T) {
	twilio := &fakeTwilio{status: http.StatusCreated, body: `{"sid":"SM1"}`}
	sid, err := NewClient(twilio).Send(context.Background(), testAccount, " +15551234567 ", "Hello there")
	if err != nil || sid != "SM1" {
		t.Fatalf("sid=%q err=%v", sid, err)
	}
	if got := twilio.last.URL.String(); got != "https://api.twilio.com/2010-04-01/Accounts/AC123/Messages.json" {
		t.Fatalf("posted to %s", got)
	}
	if user, pass, ok := twilio.last.BasicAuth(); !ok || user != "AC123" || pass != "tok" {
		t.Fatalf("signed in as %q", user)
	}
	if twilio.form.Get("To") != "+15551234567" || twilio.form.Get("From") != "+15550001111" || twilio.form.Get("Body") != "Hello there" || twilio.form.Has("MessagingServiceSid") {
		t.Fatalf("form=%v", twilio.form)
	}
}

func TestClientSendThroughAMessagingService(t *testing.T) {
	twilio := &fakeTwilio{status: http.StatusCreated, body: `{"sid":"SM1"}`}
	account := testAccount
	account.Sender = "MG0123456789abcdef0123456789abcdef"
	if _, err := NewClient(twilio).Send(context.Background(), account, "+15551234567", "Hello"); err != nil {
		t.Fatal(err)
	}
	if twilio.form.Get("MessagingServiceSid") != account.Sender || twilio.form.Has("From") {
		t.Fatalf("form=%v", twilio.form)
	}
}

func TestProblemOfSortsTwilioAnswers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
		want   Problem
		reason string
	}{
		{"opted out", 400, `{"code":21610,"message":"unsubscribed"}`, nil, ProblemStopped, ReasonStopped},
		{"invalid number", 400, `{"code":21211,"message":"bad To"}`, nil, ProblemNumber, ReasonNumber},
		{"landline", 400, `{"code":21614,"message":"not mobile"}`, nil, ProblemNumber, ReasonNumber},
		{"wrong token", 401, `{"code":20003,"message":"Authenticate"}`, nil, ProblemAccount, ReasonAccount},
		{"sender not owned", 400, `{"code":21660,"message":"mismatch"}`, nil, ProblemAccount, ReasonAccount},
		{"other refusal", 400, `{"code":21617,"message":"too long"}`, nil, ProblemRefused, ReasonRefused},
		{"busy", 429, `{"code":20429,"message":"slow down"}`, nil, ProblemPassing, ReasonUnreachable},
		{"down", 503, `oops`, nil, ProblemPassing, ReasonUnreachable},
		{"no network", 0, ``, errors.New("dial tcp: timeout"), ProblemPassing, ReasonUnreachable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewClient(&fakeTwilio{status: tc.status, body: tc.body, err: tc.err}).Send(context.Background(), testAccount, "+15551234567", "Hello")
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := ProblemOf(err); got != tc.want {
				t.Fatalf("ProblemOf = %v, want %v (%v)", got, tc.want, err)
			}
			if got := Reason(err); got != tc.reason {
				t.Fatalf("Reason = %q", got)
			}
		})
	}
}

func TestClientStopsAskingATwilioThatIsDown(t *testing.T) {
	twilio := &fakeTwilio{status: http.StatusServiceUnavailable, body: `{"message":"upstream down"}`}
	client := NewClient(twilio)
	for i := range 5 {
		if _, err := client.Send(context.Background(), testAccount, "+15551234567", "hello"); err == nil {
			t.Fatalf("attempt %d: expected error on 503", i+1)
		}
	}
	_, err := client.Send(context.Background(), testAccount, "+15551234567", "hello")
	if !errors.Is(err, resilience.ErrCircuitOpen) || twilio.calls != 5 {
		t.Fatalf("expected the circuit open after 5 failures, got %v (calls=%d)", err, twilio.calls)
	}
	if ProblemOf(err) != ProblemPassing {
		t.Fatal("an open circuit is a passing problem")
	}
}

func TestARefusalDoesNotOpenTheCircuit(t *testing.T) {
	twilio := &fakeTwilio{status: http.StatusBadRequest, body: `{"code":21211}`}
	client := NewClient(twilio)
	for range 8 {
		_, _ = client.Send(context.Background(), testAccount, "+15551234567", "hello")
	}
	if twilio.calls != 8 {
		t.Fatalf("calls=%d: refusals of one number must not stop texts to others", twilio.calls)
	}
}

func TestValidSignature(t *testing.T) {
	// The worked example of Twilio's own documentation.
	url := "https://mycompany.com/myapp.php?foo=1&bar=2"
	form := neturl.Values{
		"CallSid": {"CA1234567890ABCDE"}, "Caller": {"+12349013030"}, "Digits": {"1234"},
		"From": {"+12349013030"}, "To": {"+18005551212"},
	}
	const documented = "0/KCTR6DLpKmkAf8muzZqo1nDgQ="
	if got := Signature("12345", url, form); got != documented {
		t.Fatalf("Signature = %q, want Twilio's %q", got, documented)
	}
	if !ValidSignature("12345", url, form, documented) {
		t.Fatal("Twilio's own signature was refused")
	}
	tampered := neturl.Values{}
	for k, v := range form {
		tampered[k] = v
	}
	tampered["From"] = []string{"+12349013031"}
	for name, ok := range map[string]bool{
		"another token": ValidSignature("54321", url, form, documented),
		"another url":   ValidSignature("12345", url+"x", form, documented),
		"changed form":  ValidSignature("12345", url, tampered, documented),
		"no signature":  ValidSignature("12345", url, form, ""),
		"not base64":    ValidSignature("12345", url, form, "!!!"),
		"short":         ValidSignature("12345", url, form, "AAAA"),
		"no token":      ValidSignature("", url, form, Signature("", url, form)),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReadReply(t *testing.T) {
	for _, tc := range []struct {
		body, optOut string
		want         Reply
	}{
		{"STOP", "", ReplyStop}, {" stop. ", "", ReplyStop}, {"Unsubscribe", "", ReplyStop}, {"cancel", "", ReplyStop},
		{"START", "", ReplyStart}, {"yes", "", ReplyStart}, {"unstop", "", ReplyStart},
		{"please stop calling me about the table", "", ReplyOther}, {"thanks!", "", ReplyOther}, {"", "", ReplyOther},
		{"arrêt", "STOP", ReplyStop}, {"hola", "START", ReplyStart}, {"STOP", "HELP", ReplyOther},
	} {
		if got := ReadReply(tc.body, tc.optOut); got != tc.want {
			t.Errorf("ReadReply(%q, %q) = %v, want %v", tc.body, tc.optOut, got, tc.want)
		}
	}
}

func TestComposeKeepsOneMessageWhereItCan(t *testing.T) {
	text := Compose("Luigi’s Pizza", "Your table for 4 is booked for Sat 3 Jan, 19:30.", StopHint)
	if text != "Luigi's Pizza: Your table for 4 is booked for Sat 3 Jan, 19:30. Reply STOP to opt out." {
		t.Fatalf("text = %q", text)
	}
	if units, gsm := Length(text); !gsm || units > SingleGSM {
		t.Fatalf("units=%d gsm=%v", units, gsm)
	}

	long := strings.Repeat("a", 130)
	if got := Compose("Shop", long, "https://example.com/a-long-link-that-does-not-fit", StopHint); got != "Shop: "+long+" "+StopHint {
		t.Fatalf("an extra that does not fit is left out and a later one that does is kept: %q", got)
	}
	if got := Compose("Shop", strings.Repeat("a", 170), StopHint); got != "Shop: "+strings.Repeat("a", 170) {
		t.Fatalf("the first part is never cut: %q", got)
	}
	if got := Compose(strings.Repeat("N", 50), "Hi."); got != strings.Repeat("N", 30)+": Hi." {
		t.Fatalf("a long company name is shortened: %q", got)
	}
	if got := Compose("", "Line one\nline  two"); got != "Line one line two" {
		t.Fatalf("got %q", got)
	}
}

func TestLengthCountsAsTheNetworkDoes(t *testing.T) {
	for _, tc := range []struct {
		text  string
		units int
		gsm   bool
	}{
		{"Hello", 5, true}, {"Price: 5€", 10, true}, {"[ok]", 6, true}, {"مرحبا", 5, false}, {"Hi 👋", 5, false},
	} {
		if units, gsm := Length(tc.text); units != tc.units || gsm != tc.gsm {
			t.Errorf("Length(%q) = %d, %v; want %d, %v", tc.text, units, gsm, tc.units, tc.gsm)
		}
	}
	if !FitsOne(strings.Repeat("a", 160)) || FitsOne(strings.Repeat("a", 161)) || !FitsOne(strings.Repeat("م", 70)) || FitsOne(strings.Repeat("م", 71)) {
		t.Fatal("one message is 160 characters of the phone alphabet or 70 of another script")
	}
}

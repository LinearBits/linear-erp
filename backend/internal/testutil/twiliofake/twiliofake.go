// Package twiliofake stands in for Twilio in tests: it is the outbound seam
// the text client sends through, keeps what was sent and answers as told.
// Nothing reaches the network.
package twiliofake

import (
	"context"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
)

// Text is one text Twilio was asked to send.
type Text struct {
	AccountSID, Token string
	To, From, Service string
	Body              string
}

type answer struct {
	status, code int
	message      string
}

// Twilio is a fake Twilio. The zero value takes every text.
type Twilio struct {
	mu      sync.Mutex
	texts   []Text
	calls   int
	token   string
	down    bool
	refused map[string]answer
}

// RequireToken makes the fake refuse every other auth token, as Twilio does.
func (f *Twilio) RequireToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = token
}

// Down makes every request fail with 503 until it is called with false.
func (f *Twilio) Down(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
}

// Refuse makes texts to a number fail with Twilio's error code.
func (f *Twilio) Refuse(to string, code int, message string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refused == nil {
		f.refused = map[string]answer{}
	}
	f.refused[to] = answer{status: http.StatusBadRequest, code: code, message: message}
}

// Texts are the texts taken so far.
func (f *Twilio) Texts() []Text {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Text(nil), f.texts...)
}

// Calls counts the requests made, taken or not.
func (f *Twilio) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Do implements the text client's outbound seam.
func (f *Twilio) Do(_ context.Context, req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "api.twilio.com" || req.Method != http.MethodPost {
		return nil, fmt.Errorf("twiliofake: unexpected request %s %s", req.Method, req.URL)
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	form, err := neturl.ParseQuery(string(raw))
	if err != nil {
		return nil, err
	}
	sid, token, _ := req.BasicAuth()
	text := Text{AccountSID: sid, Token: token, To: form.Get("To"), From: form.Get("From"), Service: form.Get("MessagingServiceSid"), Body: form.Get("Body")}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	switch refusal, refused := f.refused[text.To]; {
	case f.down:
		return respond(http.StatusServiceUnavailable, `{"message":"Service unavailable"}`), nil
	case !strings.HasSuffix(req.URL.Path, "/Accounts/"+sid+"/Messages.json"):
		return respond(http.StatusNotFound, `{"code":20404,"message":"The requested resource was not found"}`), nil
	case f.token != "" && token != f.token:
		return respond(http.StatusUnauthorized, `{"code":20003,"message":"Authenticate"}`), nil
	case refused:
		return respond(refusal.status, fmt.Sprintf(`{"code":%d,"message":%q}`, refusal.code, refusal.message)), nil
	}
	f.texts = append(f.texts, text)
	return respond(http.StatusCreated, fmt.Sprintf(`{"sid":"SM%032d"}`, len(f.texts))), nil
}

func respond(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}
}

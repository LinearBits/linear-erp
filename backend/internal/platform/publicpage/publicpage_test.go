package publicpage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

func TestAddressIsBelowErpOnce(t *testing.T) {
	for base, want := range map[string]string{
		"":                               "",
		"  ":                             "",
		"https://shop.example.com":       "https://shop.example.com/erp/book/manage",
		"https://shop.example.com/":      "https://shop.example.com/erp/book/manage",
		"https://shop.example.com/erp":   "https://shop.example.com/erp/book/manage",
		"https://shop.example.com/erp/ ": "https://shop.example.com/erp/book/manage",
	} {
		assert.Equal(t, want, Address(config.Config{AppBaseURL: base}, "/book/manage"), "base %q", base)
	}
}

func TestSecretsAreRandomAndOnlyTheirHashIsKept(t *testing.T) {
	a, hashA := NewSecret()
	b, hashB := NewSecret()
	assert.NotEqual(t, a, b)
	assert.NotEqual(t, hashA, hashB)
	assert.Len(t, hashA, 64)
	assert.NotContains(t, hashA, a)
	assert.Equal(t, hashA, Hash(" "+a+"\n"), "a token pasted with spaces around it")
	assert.True(t, IsSecret(a))
	for _, bad := range []string{"", "x", hashA, a[:20], a + "=", strings.Repeat("?", 43), NewToken(16)} {
		assert.False(t, IsSecret(bad), "%q", bad)
	}
}

func TestDevice(t *testing.T) {
	for agent, want := range map[string]string{
		"": "Unknown device",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1":    "Safari on iPhone",
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Mobile Safari/537.36":                      "Chrome on Android",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0":              "Edge on Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:145.0) Gecko/20100101 Firefox/145.0":                                                       "Firefox on Mac",
		"Mozilla/5.0 (Linux; Android 14; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36": "Samsung Internet on Android",
		"curl/8.7.1": "Unknown device",
		"Mozilla/5.0 (X11; Linux x86_64) <script>alert(1)</script>": "Linux",
	} {
		assert.Equal(t, want, Device(agent), "%q", agent)
	}
}

// What a rule answers without words of the company's own names the rule, and
// the role it asks for. That is not for a visitor.
func TestAVisitorIsNotToldOfTheRule(t *testing.T) {
	const neutral = "This cannot be done online. Please contact us."
	rule := rulehooks.Rule{Key: "record.appointment.create", Title: `No "walk-ins" of Mr Adel`}
	for name, c := range map[string]struct {
		answer map[string]any
		status int
		want   string
	}{
		"refused":                          {map[string]any{"allowed": false}, http.StatusUnprocessableEntity, neutral},
		"refused in the company's words":   {map[string]any{"allowed": false, "message": "Please call us."}, http.StatusUnprocessableEntity, "Please call us."},
		"asks for a role":                  {map[string]any{"require_role": "night_guard"}, http.StatusUnprocessableEntity, neutral},
		"cannot run":                       {map[string]any{"allowed": "perhaps"}, http.StatusServiceUnavailable, neutral},
		"asks for a role in its own words": {map[string]any{"require_role": "night_guard", "message": "Ask at the desk."}, http.StatusUnprocessableEntity, "Ask at the desk."},
	} {
		h := Handler("bookings", "booking_page", func(r *http.Request, _ struct{}) (any, error) {
			_, err := rulehooks.Weigh(r.Context(), rule, c.answer)
			return nil, err
		})
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`)))
		body := rec.Body.String()
		assert.Equal(t, c.status, rec.Code, name)
		assert.Contains(t, body, `"message":"`+c.want+`"`, name)
		for _, inside := range []string{"Adel", "walk-ins", "guard", "rule_title", "turn it off"} {
			assert.NotContains(t, body, inside, name)
		}
	}
	plain := apperr.Conflict("That time was just taken.")
	assert.Equal(t, error(plain), ForVisitor(plain))
	assert.NoError(t, ForVisitor(nil))
}

func TestHandlerAnswersAreNotKept(t *testing.T) {
	type body struct {
		Token string `json:"token"`
	}
	h := Handler("sales", "shared_document", func(_ *http.Request, b body) (any, error) {
		if b.Token == "" {
			return nil, apperr.NotFoundMsg("gone")
		}
		return map[string]string{"token": b.Token}, nil
	})
	call := func(payload string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload)))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		return rec
	}
	assert.Equal(t, http.StatusOK, call(`{"token":"t"}`).Code)
	assert.Equal(t, http.StatusNotFound, call(`{}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, call(`{"token":`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, call(`{"token":"`+strings.Repeat("x", maxBody)+`"}`).Code)
}

// A company can have a rule on what visitors of its pages send, whichever
// module the page belongs to.
func TestAFormComesFromAVisitor(t *testing.T) {
	var user any
	h := Handler("bookings", "booking_page_book", func(r *http.Request, _ struct{}) (any, error) {
		facts, err := rulehooks.New(rulehooks.Config{}).Facts(r.Context(), rulehooks.Record("Booking", rulehooks.Create),
			rulehooks.Rule{Reads: []string{"user.via"}}, rulehooks.Subject{})
		user = facts["user"]
		return nil, err
	})
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`)))
	assert.Equal(t, map[string]any{"via": rulehooks.ViaOnline}, user)
}

func TestAtLeastWaitsOutTheTimeAndStopsWithTheRequest(t *testing.T) {
	started := time.Now()
	AtLeast(context.Background(), started, 30*time.Millisecond)
	if took := time.Since(started); took < 30*time.Millisecond {
		t.Fatalf("waited %s", took)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	started = time.Now()
	AtLeast(gone, started, time.Minute)
	AtLeast(context.Background(), started.Add(-time.Hour), time.Minute)
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("waited %s for nobody", took)
	}
}

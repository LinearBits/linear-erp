package service

import (
	"context"
	"errors"
	"flag"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type rateFeedStub struct {
	body    string
	status  int
	err     error
	calls   int
	request *http.Request
}

func (s *rateFeedStub) Do(_ context.Context, req *http.Request) (*http.Response, error) {
	s.calls++
	s.request = req
	if s.err != nil {
		return nil, s.err
	}
	return &http.Response{StatusCode: s.status, Body: io.NopCloser(strings.NewReader(s.body))}, nil
}

const rateFeedFixture = `[
	{"date":"2026-10-01","base":"USD","quote":"EGP","rate":48},
	{"date":"2026-10-01","base":"USD","quote":"EUR","rate":0.8},
	{"date":"2026-10-02","base":"USD","quote":"EGP","rate":52},
	{"date":"2026-10-02","base":"USD","quote":"USD","rate":1},
	{"date":"2026-10-02","base":"USD","quote":"NOK","rate":10.4},
	{"date":"2026-10-02","base":"USD","quote":"AAVE","rate":0.01}
]`

func TestExchangeRateJobQuotes(t *testing.T) {
	today := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	stub := &rateFeedStub{body: rateFeedFixture, status: 200}
	quotes, err := fetchDailyQuotes(t.Context(), stub, today)
	if err != nil {
		t.Fatal(err)
	}
	if stub.request.Method != http.MethodGet || stub.request.URL.String() != "https://api.frankfurter.dev/v2/rates?base=USD&from=2026-09-25&to=2026-10-02" {
		t.Fatalf("unexpected feed request %v", stub.request)
	}
	for _, tc := range []struct {
		from, base string
		want       float64
		date       string
	}{
		{"USD", "EGP", 52, "2026-10-02"},
		{"EGP", "USD", 1.0 / 52, "2026-10-02"},
		{"EUR", "EGP", 60, "2026-10-01"},
		{"NOK", "EGP", 5, "2026-10-02"},
		{"EUR", "NOK", 0, ""},
		{"EUR", "ZZZ", 0, ""},
	} {
		q, ok := quotes.rate(tc.from, tc.base, today)
		if ok != (tc.want != 0) || ok && (math.Abs(q.Rate-tc.want) > 1e-10 || q.Date.Format(time.DateOnly) != tc.date) {
			t.Errorf("%s to %s got %+v, %v", tc.from, tc.base, q, ok)
		}
	}
}

func TestExchangeRateJobRejectsBadFeeds(t *testing.T) {
	today := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	for name, feed := range map[string]*rateFeedStub{
		"offline":      {err: errors.New("offline")},
		"limited":      {status: 429, body: rateFeedFixture},
		"oversize":     {status: 200, body: rateFeedFixture + strings.Repeat(" ", maxRateFeedBytes)},
		"empty":        {status: 200, body: "[]"},
		"malformed":    {status: 200, body: "["},
		"wrong base":   {status: 200, body: strings.Replace(rateFeedFixture, "USD", "EUR", 1)},
		"invalid rate": {status: 200, body: strings.Replace(rateFeedFixture, "48", "0", 1)},
		"duplicate":    {status: 200, body: strings.Replace(rateFeedFixture, "NOK", "EGP", 1)},
		"future":       {status: 200, body: strings.Replace(rateFeedFixture, "10-01", "10-03", 1)},
		"stale":        {status: 200, body: strings.ReplaceAll(rateFeedFixture, "2026", "2025")},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := fetchDailyQuotes(t.Context(), feed, today); err == nil {
				t.Fatal("invalid feed was accepted")
			}
		})
	}
}

var liveExchangeRateTest = flag.Bool("live-exchange-rates", false, "verify the public reference rate feed")

func TestExchangeRateJobLiveFeed(t *testing.T) {
	if !*liveExchangeRateTest {
		t.Skip("requires an explicit live feed check")
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	quotes, err := fetchDailyQuotes(t.Context(), pluginkit.NewSafeEgress(20*time.Second), today)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := quotes.rate("USD", "EGP", today); !ok {
		t.Fatal("no recent USD to EGP quote")
	}
}

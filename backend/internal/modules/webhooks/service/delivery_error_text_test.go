package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// The delivery log explains a failed request in plain words, without Go's
// `Post "url": …` wrapper.
func TestDeliveryErrorText(t *testing.T) {
	post := func(err error) error { return &url.Error{Op: "Post", URL: "https://hooks.example.test/h", Err: err} }
	for _, tc := range []struct {
		err  error
		want string
	}{
		{post(context.DeadlineExceeded), "did not answer within 10 seconds"},
		{post(safehttp.ErrBlockedAddress), "private network"},
		{post(&net.DNSError{Err: "no such host", Name: "hooks.example.test", IsNotFound: true}), "host name could not be found"},
		{post(errors.New("connection refused")), "Could not reach the endpoint: connection refused"},
	} {
		got := deliveryErrorText(tc.err)
		if !strings.Contains(got, tc.want) || strings.Contains(got, "Post \"") {
			t.Errorf("deliveryErrorText(%v) = %q, want it to say %q", tc.err, got, tc.want)
		}
	}
}

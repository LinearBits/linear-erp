package http

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestPageRequestExtremePageDoesNotOverflow(t *testing.T) {
	_, offset := (PageRequest{Page: math.MaxInt, Size: MaxPageSize}).Normalize()
	if offset != math.MaxInt32 {
		t.Fatalf("offset = %d", offset)
	}
}

func TestTraceparentRejectsInvalidTraceContext(t *testing.T) {
	for _, header := range []string{
		"00-00000000000000000000000000000000-b7ad6b7169203331-01",
		"00-0af7651916cd43dd8448eb211c80319c-0000000000000000-01",
		"ff-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
		"00-0af7651916cd43dd8448eb211c80319c-short-01",
		"00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-xx",
	} {
		if got := parseTraceparentTraceID(header); got != "" {
			t.Errorf("invalid traceparent accepted: %q", header)
		}
	}
}

func TestTraceStateRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"vendor=a,vendor=b", "missing-equals", "vendor=" + strings.Repeat("x", 513)} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("tracestate", value)
		TraceparentContextMiddleware(true)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			if state := logging.TraceStateFromContext(request.Context()); state != "" {
				t.Errorf("invalid tracestate logged: %q", state)
			}
		})).ServeHTTP(httptest.NewRecorder(), r)
	}
}

func TestDecodeJSONRejectsTrailingPayloadAndOversizeWhitespace(t *testing.T) {
	for _, decoder := range []struct {
		name   string
		decode func(*http.Request, any) error
	}{{"normal", DecodeJSON}, {"strict", DecodeJSONStrict}} {
		for _, payload := range []string{`{"name":"a"} {}`, `{"name":"a"} broken`, `{"name":"a"}` + strings.Repeat(" ", MaxRequestBodyBytes)} {
			t.Run(decoder.name+"/"+payload[:14], func(t *testing.T) {
				var target struct{ Name string }
				r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))
				if err := decoder.decode(r, &target); err == nil {
					t.Fatal("invalid payload accepted")
				}
			})
		}
	}
}

func TestDecodeJSONRejectsNullWithoutMutatingDestination(t *testing.T) {
	for _, decode := range []func(*http.Request, any) error{DecodeJSON, DecodeJSONStrict} {
		for _, payload := range []string{"null", " null ", `{"name":"changed"} {}`} {
			dst := map[string]any{"name": "original"}
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))
			if err := decode(r, &dst); err == nil {
				t.Errorf("invalid payload %q accepted", payload)
			}
			if dst["name"] != "original" {
				t.Errorf("rejected payload mutated destination: %v", dst)
			}
		}
		if err := decode(&http.Request{}, &struct{}{}); err == nil {
			t.Fatal("request with nil body accepted")
		}
	}
}

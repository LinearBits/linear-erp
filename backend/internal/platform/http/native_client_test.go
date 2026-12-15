package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginCheckMiddleware_NativeClient(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mw := OriginCheckMiddleware([]string{"https://app.example.com"})(next)

	for _, tc := range []struct {
		name    string
		channel string
		origin  string
		referer string
		want    int
	}{
		{"native app without origin passes", "mobile", "", "", http.StatusTeapot},
		{"channel is case-insensitive", "Mobile", "", "", http.StatusTeapot},
		{"other channel without origin is refused", "web", "", "", http.StatusForbidden},
		{"browser claiming mobile with a foreign origin is refused", "mobile", "https://evil.example", "", http.StatusForbidden},
		{"browser claiming mobile with a referer is checked", "mobile", "", "https://evil.example/page", http.StatusForbidden},
		{"browser claiming mobile from an allowed origin passes", "mobile", "https://app.example.com", "", http.StatusTeapot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/login", http.NoBody)
			req.Header.Set(NativeClientHeader, tc.channel)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			rec := httptest.NewRecorder()
			mw.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

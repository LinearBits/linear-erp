package erp

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"
	"github.com/LinearBits/linear-bits/shared/httputil"
)

const (
	maxCoreAuthRequest  = 16 << 10
	maxCoreAuthResponse = 1 << 20
)

func forwardCoreAuth(cfg StandalonePortsConfig, path string) http.HandlerFunc {
	opts := egress.Options{Name: "erp_core_auth", Timeout: 10 * time.Second, NoRedirect: true}
	if cfg.HTTPClient != nil {
		// Reuse the configured transport without sharing a cookie jar between users.
		opts.Transport = cfg.HTTPClient.Transport
	}
	client := egress.NewClient(opts)
	base, err := url.Parse(strings.TrimSpace(cfg.CorePlatformURL))
	if err != nil || base.Hostname() == "" || (base.Scheme != "https" && base.Scheme != "http") ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return coreAuthUnavailable
	}
	var target string
	switch path {
	case "/api/auth/login":
		target = base.JoinPath("api/auth/login").String()
	case "/api/auth/logout":
		target = base.JoinPath("api/auth/logout").String()
	default:
		return coreAuthUnavailable
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCoreAuthRequest))
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				httputil.WriteErrForRequest(w, r, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
				return
			}
			httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_body", "invalid request body")
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, bytes.NewReader(body))
		if err != nil {
			coreAuthUnavailable(w, r)
			return
		}
		for _, name := range []string{"Origin", "Cookie", "Content-Type"} {
			for _, value := range r.Header.Values(name) {
				req.Header.Add(name, value)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			coreAuthUnavailable(w, r)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || (resp.StatusCode >= 300 && resp.StatusCode < 400) {
			coreAuthUnavailable(w, r)
			return
		}
		payload, err := io.ReadAll(io.LimitReader(resp.Body, maxCoreAuthResponse+1))
		if err != nil || len(payload) > maxCoreAuthResponse {
			coreAuthUnavailable(w, r)
			return
		}
		for _, name := range []string{"Set-Cookie", "Content-Type", "Retry-After"} {
			for _, value := range resp.Header.Values(name) {
				w.Header().Add(name, value)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if len(payload) > 0 {
			if _, err := w.Write(payload); err != nil {
				return
			}
		}
	}
}

func coreAuthUnavailable(w http.ResponseWriter, r *http.Request) {
	httputil.WriteErrForRequest(w, r, http.StatusBadGateway, "unavailable", "authentication service unavailable")
}

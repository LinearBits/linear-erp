package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	defaultAIRequestTimeout = 30 * time.Second
	maxAIResponseBytes      = 4 << 20
	maxAIErrorDrainBytes    = 64 << 10
)

type llmJSONRequest struct {
	providerDisplay    string
	url                string
	statusLabel        string
	marshalEvent       string
	requestBuildEvent  string
	requestFailedEvent string
	decodeEvent        string
	failureLocation    string
	setHeaders         func(*http.Request)
}

// classifyLLMStatus maps provider HTTP status codes to app errors.
func classifyLLMStatus(provider string, status int) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusBadRequest:
		return apperr.BadRequest(provider + " API rejected the request (400)")
	case http.StatusUnauthorized:
		// The provider refused the platform's key, not the caller's session: a
		// 401 from this API makes the client refresh its token and sign out.
		return apperr.ServiceUnavailable(provider + " API key is invalid or missing")
	case http.StatusTooManyRequests:
		return apperr.RateLimited(provider + " API rate limit exceeded; retry after a moment")
	default:
		if status >= 500 {
			return apperr.Internal("AI service temporarily unavailable", nil)
		}
		return apperr.Internal(provider+" API returned unexpected status", nil)
	}
}

func (s *defaultService) doJSONRequest(ctx context.Context, opts llmJSONRequest, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, opts.marshalEvent, opts.failureLocation, "marshal", err)
	}

	timeout := defaultAIRequestTimeout
	if s.client != nil && s.client.Timeout > 0 {
		timeout = s.client.Timeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, opts.url, bytes.NewReader(body))
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, opts.requestBuildEvent, opts.failureLocation, "new_request", err)
	}
	if opts.setHeaders != nil {
		opts.setHeaders(httpReq)
	}

	var resp *http.Response
	var statusCode int
	if err := s.cb.Execute(reqCtx, func(ctx context.Context) error {
		r, doErr := s.client.Do(httpReq)
		if doErr != nil {
			if r != nil && r.Body != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, maxAIErrorDrainBytes))
				_ = r.Body.Close()
			}
			return doErr
		}
		statusCode = r.StatusCode
		if r.StatusCode >= 500 {
			if r.Body != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, maxAIErrorDrainBytes))
				_ = r.Body.Close()
			}
			return fmt.Errorf("%s API status %d", opts.statusLabel, r.StatusCode)
		}
		resp = r
		return nil
	}); err != nil {
		if statusCode > 0 {
			if statusErr := classifyLLMStatus(opts.providerDisplay, statusCode); statusErr != nil {
				return statusErr
			}
		}
		return logging.LogInfraErrorAndReturn(ctx, opts.requestFailedEvent, opts.failureLocation, "http_do", err)
	}
	if resp == nil || resp.Body == nil {
		return logging.LogInfraErrorAndReturn(ctx, opts.decodeEvent, opts.failureLocation, "empty_body", fmt.Errorf("%s API returned empty body", opts.statusLabel))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAIErrorDrainBytes))
		_ = resp.Body.Close()
	}()

	if statusErr := classifyLLMStatus(opts.providerDisplay, resp.StatusCode); statusErr != nil {
		return statusErr
	}
	limited := &io.LimitedReader{R: resp.Body, N: maxAIResponseBytes + 1}
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, opts.decodeEvent, opts.failureLocation, "decode", err)
	}
	if limited.N == 0 {
		return logging.LogInfraErrorAndReturn(ctx, opts.decodeEvent, opts.failureLocation, "response_too_large", fmt.Errorf("%s API response exceeded %d bytes", opts.statusLabel, maxAIResponseBytes))
	}
	return nil
}

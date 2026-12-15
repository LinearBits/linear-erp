package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestDecodeOptionalJSON(t *testing.T) {
	type payload struct {
		ChangeSummary string `json:"changeSummary"`
	}
	tests := []struct {
		name    string
		body    *string
		want    string
		wantErr bool
	}{
		{name: "no body"},
		{name: "empty body", body: ptr("")},
		{name: "whitespace only", body: ptr(" \n\t ")},
		{name: "object", body: ptr(`{"changeSummary":"tighten limits"}`), want: "tighten limits"},
		{name: "object after whitespace", body: ptr("\n  {\"changeSummary\":\"x\"}"), want: "x"},
		{name: "empty object", body: ptr(`{}`)},
		{name: "malformed", body: ptr(`{"changeSummary":`), wantErr: true},
		{name: "null", body: ptr(`null`), wantErr: true},
		{name: "trailing data", body: ptr(`{} {}`), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			if tt.body != nil {
				req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(*tt.body))
			}
			got := payload{}
			err := DecodeOptionalJSON(req, &got)
			if tt.wantErr {
				if !apperr.IsBadRequest(err) {
					t.Fatalf("expected a bad request, got %v", err)
				}
				return
			}
			if err != nil || got.ChangeSummary != tt.want {
				t.Fatalf("got=%+v err=%v", got, err)
			}
		})
	}
}

func TestDecodeOptionalJSON_RejectsAnOversizedBody(t *testing.T) {
	body := `{"changeSummary":"` + strings.Repeat("a", MaxRequestBodyBytes) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var dst struct {
		ChangeSummary string `json:"changeSummary"`
	}
	if err := DecodeOptionalJSON(req, &dst); !apperr.IsBadRequest(err) {
		t.Fatalf("expected a bad request, got %v", err)
	}
}

func ptr(s string) *string { return &s }

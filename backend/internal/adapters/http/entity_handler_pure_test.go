package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestParseCSVFields(t *testing.T) {
	if parseCSVFields("") != nil || parseCSVFields("   ") != nil {
		t.Fatal("empty")
	}
	if got := parseCSVFields("a,b"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v", got)
	}
	if got := parseCSVFields(" a , , b "); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if got := parseCSVFields(",,,,"); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestInt32Clamped(t *testing.T) {
	if int32Clamped(0) != 0 || int32Clamped(-1) != 0 {
		t.Fatal()
	}
	if int32Clamped(100) != 100 {
		t.Fatal()
	}
}

func TestIsClientDisconnectedDecodeError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !isClientDisconnectedDecodeError(ctx, errors.New("x")) {
		t.Fatal("ctx canceled")
	}
	if !isClientDisconnectedDecodeError(context.Background(), context.Canceled) {
		t.Fatal("err canceled")
	}
	if isClientDisconnectedDecodeError(context.Background(), nil) {
		t.Fatal()
	}
	if !isClientDisconnectedDecodeError(context.Background(), errors.New("broken pipe")) {
		t.Fatal()
	}
}

func TestValidateSortParam(t *testing.T) {
	if err := validateSortParam("product", ""); err != nil {
		t.Fatal("empty should pass")
	}
	if err := validateSortParam("product", "created_at,-custom_attr,+id"); err == nil {
		t.Fatal("custom_attr should not be in default allowlist")
	}
	if err := validateSortParam("product", "-created_at"); err != nil {
		t.Fatalf("desc prefix: %v", err)
	}
	if err := validateSortParam("product", "-created_at"); err != nil {
		t.Fatalf("created_at: %v", err)
	}
	if err := validateSortParam("product", "name;DROP TABLE products"); err == nil {
		t.Fatal("SQL injection should fail")
	}
	if err := validateSortParam("product", "../traversal"); err == nil {
		t.Fatal("path traversal should fail")
	}
}

func TestSchemaEndpointAllowed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = r.WithContext(tenant.WithScope(r.Context(), tenant.Scope{Role: "tenant_admin"}))
	if schemaEndpointAllowed(r) {
		t.Fatal("expected tenant_admin blocked")
	}
	r = r.WithContext(tenant.WithScope(r.Context(), tenant.Scope{Role: "platform_admin"}))
	if !schemaEndpointAllowed(r) {
		t.Fatal("expected platform_admin allowed")
	}
}

func TestParseCSVFieldsMaxCount(t *testing.T) {
	// Build 60 fields — must be capped at 50
	fields := strings.Repeat("a,", 60)
	got := parseCSVFields(fields)
	if len(got) != maxCSVFieldCount {
		t.Fatalf("expected %d fields, got %d", maxCSVFieldCount, len(got))
	}
}

func TestValidateSearchAndGroupParams(t *testing.T) {
	if err := validateSearchAndGroupParams("product", "", false, []string{"ok_field"}); err != nil {
		t.Fatal(err)
	}
	if err := validateSearchAndGroupParams("product", "bad;", false, nil); err == nil {
		t.Fatal()
	}
	if err := validateSearchAndGroupParams("product", "", false, []string{"bad;"}); err == nil {
		t.Fatal()
	}
	if err := validateSearchAndGroupParams("product", "custom_field", true, nil); err == nil {
		t.Fatal("expected unstable group_by rejection")
	}
}

func TestInferEntityAction(t *testing.T) {
	cases := []struct {
		path, method, want string
	}{
		{"/api/v1/entities/Product/list", http.MethodGet, "list"},
		{"/api/v1/entities/Product/schema", http.MethodGet, "schema"},
		{"/api/v1/entities/Product/p1", http.MethodGet, "get"},
		{"/api/v1/entities/Product", http.MethodGet, "list"},
		{"/api/v1/entities/Product", http.MethodPost, "create"},
		{"/api/v1/entities/Product/p1", http.MethodPatch, "update"},
		{"/api/v1/entities/Product/p1", http.MethodDelete, "delete"},
		{"/other", http.MethodGet, ""},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if got := inferEntityAction(r); got != tc.want {
			t.Errorf("%s %s: got %q want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestDecodeEntityPageRequest_EOF(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	r.ContentLength = 0
	var dst struct{}
	if err := decodeEntityPageRequest(r, &dst); err == nil {
		t.Fatal("expected error for empty body")
	}
}

func TestDecodeEntityPageRequest_OversizedBodyIsPayloadTooLarge(t *testing.T) {
	body := `{"filter":"` + strings.Repeat("a", platformhttp.MaxRequestBodyBytes) + `"}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var dst struct{}
	err := decodeEntityPageRequest(r, &dst)
	if got := apperr.HTTPStatus(err); got != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d (%v), want 413", got, err)
	}
}

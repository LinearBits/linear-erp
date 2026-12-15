package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestDecodeJSONStrict_RejectsUnknownFields(t *testing.T) {
	body := strings.NewReader(`{"name":"x","extra":1}`)
	req, err := http.NewRequest(http.MethodPost, "/", body)
	if err != nil {
		t.Fatal(err)
	}
	var dst struct {
		Name string `json:"name"`
	}
	if err := DecodeJSONStrict(req, &dst); err == nil {
		t.Fatal("expected error for unknown field")
	}
}

func TestDecodeJSONStrict_RejectsTrailingJSON(t *testing.T) {
	body := strings.NewReader(`{"name":"x"} {}`)
	req, err := http.NewRequest(http.MethodPost, "/", body)
	if err != nil {
		t.Fatal(err)
	}
	var dst struct {
		Name string `json:"name"`
	}
	if err := DecodeJSONStrict(req, &dst); err == nil {
		t.Fatal("expected error for trailing tokens")
	}
}

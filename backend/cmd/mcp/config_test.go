package main

import (
	"strings"
	"testing"
)

func TestSanitizeURL(t *testing.T) {
	got := sanitizeURL("postgres://postgres:secret@localhost:5432/linearbits?sslmode=disable")
	if got == "" || got == "postgres://postgres:secret@localhost:5432/linearbits?sslmode=disable" {
		t.Fatalf("sanitizeURL did not mask password: %q", got)
	}
}

func TestSanitizeURLMasksAKeywordConnectionString(t *testing.T) {
	for _, dsn := range []string{
		"host=db user=app password=s3cret dbname=erp sslmode=require",
		"host=db user=app password='s3 cret' dbname=erp",
		"host=db PASSWORD = s3cret",
	} {
		got := sanitizeURL(dsn)
		if strings.Contains(got, "s3") || strings.Contains(got, "cret") || !strings.Contains(got, "host=db") {
			t.Errorf("sanitizeURL(%q) = %q", dsn, got)
		}
	}
}

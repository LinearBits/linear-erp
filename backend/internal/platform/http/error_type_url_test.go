package http

import "testing"

func TestRFC7807ErrorTypeUsesConfiguredBase(t *testing.T) {
	t.Cleanup(func() { ConfigureErrorTypeBaseURL("") })

	ConfigureErrorTypeBaseURL("")
	if got, want := rfc7807ErrorType("not_found"), "https://errors.example.com/not_found"; got != want {
		t.Fatalf("default type = %q, want %q", got, want)
	}

	ConfigureErrorTypeBaseURL("https://problems.example.org/erp")
	if got, want := rfc7807ErrorType(""), "https://problems.example.org/erp/unknown"; got != want {
		t.Fatalf("configured type = %q, want %q", got, want)
	}
}

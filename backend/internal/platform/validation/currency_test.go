package validation

import (
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestCompanyCurrency(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "valid", in: "USD", want: "USD"},
		{name: "lowercase is normalized", in: "egp", want: "EGP"},
		{name: "surrounding space is trimmed", in: "  sar ", want: "SAR"},
		{name: "missing", in: "", wantErr: true},
		{name: "blank", in: "   ", wantErr: true},
		{name: "not a letter code", in: "U5D", wantErr: true},
		{name: "too long", in: "USDX", wantErr: true},
		{name: "too short", in: "US", wantErr: true},
		{name: "unknown code", in: "ABC", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CompanyCurrency(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("CompanyCurrency(%q) = %q, want error", tc.in, got)
				}
				if !apperr.IsClientStatus(err) {
					t.Fatalf("CompanyCurrency(%q) error %v is not a client (4xx) error", tc.in, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("CompanyCurrency(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
		})
	}
}

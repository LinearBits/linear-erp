package authcore

import (
	"reflect"
	"testing"
)

func TestParseFieldPermissions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		raw  string
		want map[string]map[string]bool
	}{
		{
			name: "canonical shape",
			raw:  `{"employee":{"salary":false,"name":true}}`,
			want: map[string]map[string]bool{"employee": {"salary": false, "name": true}},
		},
		{
			name: "resource keys are canonicalized and merged",
			raw:  `{"Employee":{"salary":false},"employee":{"iban":false}}`,
			want: map[string]map[string]bool{"employee": {"salary": false, "iban": false}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFieldPermissions([]byte(tc.raw))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	for _, raw := range []string{
		`{"employee":{"salary":"no"}}`,
		`{"Employee":{"hiddenFields":["salary"]}}`,
	} {
		if _, err := parseFieldPermissions([]byte(raw)); err == nil {
			t.Fatalf("expected an error for %s", raw)
		}
	}
}

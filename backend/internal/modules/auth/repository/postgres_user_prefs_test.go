package repository

import (
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestBuildPreferencesUpsert(t *testing.T) {
	cases := []struct {
		name        string
		patch       types.UserPreferencesPatch
		wantErr     bool
		wantInSQL   []string
		wantNotSQL  []string
		wantArgsLen int
	}{
		{
			name:        "merged column combines with the stored row",
			patch:       types.UserPreferencesPatch{LayoutSettings: rawPref(`{"a":1}`)},
			wantInSQL:   []string{"layout_settings = (user_preferences.layout_settings - ARRAY(", "|| EXCLUDED.layout_settings"},
			wantNotSQL:  []string{"theme_preferences"},
			wantArgsLen: 4,
		},
		{
			name:        "replaced column takes the patch",
			patch:       types.UserPreferencesPatch{SecuritySettings: rawPref(`{"a":1}`)},
			wantInSQL:   []string{"security_settings = EXCLUDED.security_settings"},
			wantArgsLen: 4,
		},
		{
			name:        "merged column sent as null resets",
			patch:       types.UserPreferencesPatch{PageVisits: rawPref(`null`)},
			wantInSQL:   []string{"page_visits = '{}'::jsonb"},
			wantArgsLen: 3,
		},
		{
			name:    "merged column must be an object",
			patch:   types.UserPreferencesPatch{TableColumns: rawPref(`["a"]`)},
			wantErr: true,
		},
		{
			name:    "merged column must be valid JSON",
			patch:   types.UserPreferencesPatch{AppSettings: rawPref(`{"a":`)},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, args, err := buildPreferencesUpsert("t1", "u1", tc.patch, time.Now())
			if tc.wantErr {
				if apperr.HTTPStatus(err) != 422 {
					t.Fatalf("want 422 validation error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range tc.wantInSQL {
				if !strings.Contains(q, s) {
					t.Fatalf("SQL missing %q:\n%s", s, q)
				}
			}
			for _, s := range tc.wantNotSQL {
				if strings.Contains(q, s+" =") {
					t.Fatalf("SQL touches %q:\n%s", s, q)
				}
			}
			if len(args) != tc.wantArgsLen {
				t.Fatalf("args = %d, want %d", len(args), tc.wantArgsLen)
			}
		})
	}
}

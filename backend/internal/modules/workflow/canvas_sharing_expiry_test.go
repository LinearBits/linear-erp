package workflow

import (
	"testing"
	"time"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
)

func TestShareLinkExpiry(t *testing.T) {
	deadline := time.Date(2026, 10, 12, 9, 30, 0, 0, time.FixedZone("AST", 3*60*60))
	cases := []struct {
		name  string
		share *workflowrepo.ShareRow
		want  string
	}{
		{name: "no share row", share: nil, want: ""},
		{name: "link without a deadline", share: &workflowrepo.ShareRow{LinkEnabled: true}, want: ""},
		{
			name:  "enabled link reports its deadline in UTC",
			share: &workflowrepo.ShareRow{LinkEnabled: true, LinkExpiresAt: &deadline},
			want:  "2026-10-12T06:30:00Z",
		},
		{
			name:  "a link that is off has no deadline",
			share: &workflowrepo.ShareRow{LinkEnabled: false, LinkExpiresAt: &deadline},
			want:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shareLinkExpiry(tc.share); got != tc.want {
				t.Fatalf("shareLinkExpiry() = %q, want %q", got, tc.want)
			}
		})
	}
}

package catalog

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

func TestTheApprovalRuleNamesEveryRecordThatIsApproved(t *testing.T) {
	var schema struct {
		Properties map[string]struct {
			Examples []string `json:"examples"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(approvalRouteInputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	if named := schema.Properties["entity_type"].Examples; !slices.Equal(named, approvalchain.RecordTypes) {
		t.Fatalf("the rule offers %v, and chains approve %v", named, approvalchain.RecordTypes)
	}
}

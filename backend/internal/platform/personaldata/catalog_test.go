package personaldata

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestPersonalTableFromScopesByCompanyID(t *testing.T) {
	withCompany := personalTable{
		PersonalTable: pluginkit.PersonalTable{Table: "invoices", Where: "t.customer_id = $2"},
		columns:       []column{{Name: "id"}, {Name: "tenant_id"}, {Name: "company_id"}, {Name: "customer_id"}},
	}
	if got := withCompany.from(); !strings.Contains(got, "AND t.company_id = $4") || !strings.Contains(got, "$4::text IS NOT NULL") {
		t.Fatalf("company-scoped table from() missing company filter: %s", got)
	}

	withoutCompany := personalTable{
		PersonalTable: pluginkit.PersonalTable{Table: "workspace_members", Where: "t.employee_id = $2"},
		columns:       []column{{Name: "id"}, {Name: "tenant_id"}, {Name: "employee_id"}},
	}
	if got := withoutCompany.from(); strings.Contains(got, "t.company_id = $4") || !strings.Contains(got, "$4::text IS NOT NULL") {
		t.Fatalf("tenant-wide table from() unexpected company filter: %s", got)
	}
}

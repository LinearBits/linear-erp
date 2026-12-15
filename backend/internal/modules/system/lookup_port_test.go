package system

import (
	"testing"

	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
)

func TestCompaniesToMaps_PreservesCurrency(t *testing.T) {
	rows := companiesToMaps([]systemtypes.Company{
		{Name: "Cairo", Currency: "EGP"},
		{Name: "New York", Currency: "USD"},
	})
	if len(rows) != 2 || rows[0]["currency"] != "EGP" || rows[1]["currency"] != "USD" {
		t.Fatalf("unexpected company currencies: %+v", rows)
	}
}

// The platform operator's company switcher is built from these rows.
func TestCompaniesToMaps_CarriesCodeTimezoneAndArchived(t *testing.T) {
	company := systemtypes.Company{Name: "Cairo", Code: "CAI", Timezone: "Africa/Cairo"}
	company.Archived = true
	row := companiesToMaps([]systemtypes.Company{company})[0]
	if row["code"] != "CAI" || row["timezone"] != "Africa/Cairo" || row["archived"] != true {
		t.Fatalf("company row = %+v, want its code, timezone and archived flag", row)
	}
}

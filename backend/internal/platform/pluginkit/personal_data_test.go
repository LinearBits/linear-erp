package pluginkit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPersonalDataDeclarationIsChecked(t *testing.T) {
	good := PersonalTable{Table: "sales", Of: PersonCustomer, Label: "Sales", Names: []string{"customer_name"}, Clear: []string{"notes"}, Set: map[string]string{"archived": "true"}}
	require.NoError(t, validateManifestPersonalData(Manifest{ID: "sales"}.WithPersonalData(good)))
	require.Equal(t, []string{"archived", "customer_name", "notes"}, good.PersonalColumns())

	for problem, change := range map[string]func(*PersonalTable){
		"not a table name":               func(p *PersonalTable) { p.Table = "sales; drop table sales" },
		"say whose data it is":           func(p *PersonalTable) { p.Of = "supplier" },
		"a label is required":            func(p *PersonalTable) { p.Label = "" },
		"is not a column name":           func(p *PersonalTable) { p.Clear = []string{`notes" = ''`} },
		"the person needs a name column": func(p *PersonalTable) { p.Person, p.Names = true, nil },
		"ClearWithName needs a Document": func(p *PersonalTable) { p.ClearWithName = []string{"address"} },
		"needs a condition and a reason": func(p *PersonalTable) { p.Blockers = []PersonalBlocker{{Where: "true"}} },
	} {
		bad := good
		change(&bad)
		require.ErrorContains(t, validateManifestPersonalData(Manifest{ID: "sales"}.WithPersonalData(bad)), problem)
	}
}

func TestPersonalTableMatch(t *testing.T) {
	require.Equal(t, "t.customer_id = $2", PersonalTable{Of: PersonCustomer}.Match())
	require.Equal(t, "t.employee_id = $2", PersonalTable{Of: PersonEmployee}.Match())
	require.Equal(t, "t.id::text = $2", PersonalTable{Of: PersonCustomer, Person: true}.Match())
	require.Equal(t, "t.performed_by = ANY ($3)", PersonalTable{Of: PersonEmployee, Where: "t.performed_by = ANY ($3)"}.Match())
}

func TestWithPersonalDataLeavesTheOriginalAlone(t *testing.T) {
	base := Manifest{ID: "a"}.WithPersonalData(PersonalTable{Table: "one"})
	first, second := base.WithPersonalData(PersonalTable{Table: "two"}), base.WithPersonalData(PersonalTable{Table: "three"})
	require.Len(t, base.PersonalData, 1)
	require.Equal(t, "two", first.PersonalData[1].Table)
	require.Equal(t, "three", second.PersonalData[1].Table)
}

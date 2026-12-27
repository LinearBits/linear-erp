package quality

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// recordsWithoutAName hold nothing a person would call them by: a balance, a
// setting, a line of another record. A gift card has a number, but that number
// pays, so it does not stand in messages and run lists.
var recordsWithoutAName = []string{
	"Approvalworkflow", "Attendance", "Auditlog", "Banksignoff", "Cashierledger", "Cashmovement", "Comment",
	"Companysettings", "Couponredemption", "Customertransaction", "Employeeloan", "Employeesalarycomponent",
	"Endofdaysnapshot", "Entityrevisions", "Exchangerate", "Finalsettlement", "Giftcard", "Idempotencyrecord",
	"Kbbookmark", "Landedcost", "Leavebalance", "Leavebalanceadjustment", "Leaverequest", "Openingbalance",
	"Payrollleaveday", "Payrollliability", "Payrollpaidday", "Posterminalconfig", "Pricehistory",
	"Productwarehousesetting", "Rolepermission", "Saleitem", "Salepromotionclaim", "Serialnumber", "Stockcountitem",
	"Stocklevel", "Stockreservation", "Stocktransferitem", "Taxentry", "Taxreport", "Tenantmodule",
	"Userpreference", "Userrole", "Usersession", "Vendoritem", "Webhook", "Webhookdeliveryqueue", "Webhooklog",
	"Workflowexecution",
}

// TestRecordsCanNameThemselves keeps "Name or number" of a workflow's texts and
// the record column of the run lists filled: every record type has one of the
// fields wftypes.RecordNameKeys reads.
func TestRecordsCanNameThemselves(t *testing.T) {
	raw, err := os.ReadFile("../../docs/entity-schemas.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schemas map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"schemas"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Schemas) < 100 {
		t.Fatalf("only %d record types were read", len(doc.Schemas))
	}
	var nameless []string
	for schema, kind := range doc.Schemas {
		named := slices.ContainsFunc(wftypes.RecordNameKeys, func(key string) bool {
			_, has := kind.Properties[key]
			return has
		})
		if !named {
			nameless = append(nameless, strings.TrimPrefix(schema, "Entity_"))
		}
	}
	for _, kind := range nameless {
		if !slices.Contains(recordsWithoutAName, kind) {
			t.Errorf("a %s has no field that names it: add its number or title to wftypes.RecordNameKeys", kind)
		}
	}
	for _, kind := range recordsWithoutAName {
		if !slices.Contains(nameless, kind) {
			t.Errorf("a %s can name itself now: take it off this list", kind)
		}
	}
}

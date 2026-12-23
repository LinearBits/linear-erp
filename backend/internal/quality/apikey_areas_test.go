package quality

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// neverOnAKey are the records no API key is given, by the reason. A new kind of
// record goes here or into authcore's apiKeyAreas.
var neverOnAKey = map[string][]string{
	"who may do what, and who is signed in": {
		"user", "userrole", "role", "rolepermission", "roletemplate", "userpreference", "usersession",
	},
	"the workspace's own settings": {
		"tenant", "tenantmodule", "module", "company", "companysettings", "systemsetting", "approvalworkflow", "importhistory",
		"idempotencyrecord", "template", "templatepartial", "receipttemplate", "tasktemplate", "bankrule",
	},
	"code and automations, which act with more than the key's permissions": {
		"workflow", "workflowexecution", "workflowtemplate", "tenantworkflowtemplate", "platformworkflowtemplate",
		"tenantlogictemplate", "platformlogictemplate", "decisiontable", "serverlessfunction",
		"webhook", "webhooklog", "webhookdeliveryqueue",
	},
	"who did what": {"auditlog", "entityrevisions", "banksignoff"},
	"what a person earns, owes and is judged on": {
		"payrollrun", "payrollpayment", "payrollliability", "payrollremittance", "payrollleaveday", "payrollpaidday",
		"payrollpayitem", "payrolltaxbracket", "payslip", "payslipline", "salarycomponent", "employeesalarycomponent",
		"employeeloan", "employeeloanentry", "finalsettlement", "finalsettlementline", "benefitenrollments", "benefitplans",
		"commissionentries", "commissionrules", "tipentries", "performancegoals", "performancereviews",
		"leavebalanceadjustment", "employeedocument", "employmentcontract",
	},
	"a gift card's code is its money":                              {"giftcard", "giftcardtransaction"},
	"mail to many customers at once is written and sent by people": {"customercampaign"},
	"what people write to themselves and each other": {
		"comment", "document", "documentversion", "kbbookmark", "notification",
	},
	"the till's own working state": {
		"posconfiguration", "poskitchenticket", "poskitchenticketitem", "parkedorder", "cashierledger",
		"cashtransactionreason", "salepromotionclaim",
	},
	"guesses, not records": {"forecastmodels", "forecastpredictions"},
}

func TestAPIKeyAreasDecideOnEveryRecord(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	refused := map[string]string{}
	for why, resources := range neverOnAKey {
		for _, r := range resources {
			refused[r] = why
		}
	}
	records := []string{"report"}
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			r := authcore.NormalizeResource(e.Name)
			records = append(records, r)
			_, given := authcore.APIKeyAreaOf(r)
			why, never := refused[r]
			switch {
			case given && never:
				t.Errorf("%s can be given to an API key and is on the list of what cannot (%s)", r, why)
			case !given && !never:
				t.Errorf("%s: decide whether an API key can be given it (authcore's apiKeyAreas, or neverOnAKey with the reason)", r)
			}
		}
	}
	for _, a := range authcore.APIKeyAreas() {
		if !slices.Contains(records, a.Resource) {
			t.Errorf("API key area %s is no record", a.Resource)
		}
	}
	for r := range refused {
		if !slices.Contains(records, r) {
			t.Errorf("neverOnAKey names %s, which is no record", r)
		}
	}
}

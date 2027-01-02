package entitypolicy

import "strings"

// A domain event carries its record as the database returned it. Before an
// event leaves the permission system (a webhook to an outside URL, a stored
// delivery row, a workflow run log) OutboundEventPayload removes what no
// subscriber was checked for: credentials, government ids, bank and card
// numbers, and pay. Pay is readable only with employeecompensation:view or the
// payroll grants, and a webhook's owner and its endpoint hold neither.

// outboundSecretTokens drop a key that contains one of them, compared
// lower-cased with "-", "_" and " " removed.
var outboundSecretTokens = []string{
	"password", "passwd", "secret", "token", "apikey", "privatekey", "accesskey",
	"authorization", "credential", "cookie", "signature", "passphrase",
}

// outboundSecretKeys drop a key equal to one of them.
var outboundSecretKeys = map[string]bool{
	"pin": true, "otp": true, "pwd": true, "jwt": true, "sessionid": true, "salt": true,
	"ssn": true, "socialsecuritynumber": true, "socialsecurity": true, "socialinsurancenumber": true,
	"nationalid": true, "nationalidnumber": true, "nationalidentitynumber": true,
	"passportnumber": true, "passportno": true, "idnumber": true,
	"bankaccount": true, "bankaccountnumber": true, "bankaccountno": true, "iban": true, "routingnumber": true,
	"cardnumber": true, "creditcardnumber": true, "pan": true, "cvc": true, "cvv": true, "cvv2": true,
	"pincode": true, "badgeid": true,
}

// outboundSecretSuffixes drop a key ending in one of them (pos_pin, pos_pin_hash, key_hash).
var outboundSecretSuffixes = []string{"pin", "pinhash", "keyhash", "cvc", "cvv", "ssn"}

// outboundTokenCounters contain "token" and are not credentials.
var outboundTokenCounters = map[string]bool{
	"maxtokens": true, "tokencount": true, "tokens": true, "totaltokens": true,
	"prompttokens": true, "completiontokens": true, "inputtokens": true, "outputtokens": true,
}

// outboundPayKeys name a person's pay wherever they appear.
var outboundPayKeys = map[string]bool{
	"salary": true, "salarytype": true, "hourlyrate": true,
	"netpay": true, "grosspay": true, "basesalary": true, "basicsalary": true, "taxablepay": true,
}

// outboundPayrollKeys are the amounts of payroll records (payslips, their
// lines, salary components, a run's totals). Their names are ordinary on other
// records ("amount", "rate"), so they are dropped only inside a payroll record.
var outboundPayrollKeys = map[string]bool{
	"totalgross": true, "totalnet": true, "totaltax": true, "totaldeductions": true,
	"totalearnings": true, "totalemployerbenefits": true, "totalemployercontributions": true,
	"taxamount": true, "unpaidleavedays": true, "unpaidleavededuction": true,
	"benefitdeductionpretax": true, "benefitdeductionposttax": true,
	"employerbenefitcontribution": true, "employercontributions": true,
	"amount": true, "rate": true, "maxbase": true,
	"principal": true, "installmentamount": true, "outstanding": true,
	"monthpay": true, "daypay": true, "totalpay": true,
	"costrecovered": true, "advancerecovered": true, "oneofftaxable": true, "commissionpay": true,
	// Of its posting, and of the notices about it.
	"debit": true, "credit": true, "totaldebit": true, "totalcredit": true,
	"amountvalue": true, "message": true,
}

var outboundPayrollEntities = map[string]bool{
	"payslip": true, "payrollrun": true, "payslipline": true, "salarycomponent": true,
	"employeesalarycomponent": true, "payrollliability": true, "payrollremittance": true, "payrollpayment": true, "employeeloan": true, "employeeloanentry": true,
	"payrollleaveday": true, "payrollpaidday": true, "payrolltaxbracket": true, "payrollpayitem": true,
	"finalsettlement": true, "finalsettlementline": true,
}

var outboundEmployeeKeys = func() map[string]bool {
	out := make(map[string]bool, len(EmployeeCompensationFields))
	for _, f := range EmployeeCompensationFields {
		out[outboundKey(f)] = true
	}
	return out
}()

func outboundKey(key string) string {
	return strings.ReplaceAll(NormalizeEntity(key), " ", "")
}

func isOutboundSecretKey(key string) bool {
	return isOutboundSecret(key, outboundKey(key))
}

func isOutboundSecret(key, normalized string) bool {
	if IsSecretField(strings.ToLower(strings.TrimSpace(key))) {
		return true
	}
	if normalized == "" || outboundTokenCounters[normalized] {
		return false
	}
	if outboundSecretKeys[normalized] {
		return true
	}
	for _, tok := range outboundSecretTokens {
		if strings.Contains(normalized, tok) {
			return true
		}
	}
	for _, suffix := range outboundSecretSuffixes {
		if strings.HasSuffix(normalized, suffix) {
			return true
		}
	}
	return false
}

// outboundContext is what kind of record the walk is inside.
type outboundContext struct{ employee, payroll bool }

// OutboundEventPayload returns a copy of an event payload that may leave the
// server. At any depth it has no credential, government id, bank or card
// number and no pay figure; an employee record (an employee.* event, an object
// whose entity_type is Employee or that sits under an "employee" key) also
// loses the rest of EmployeeCompensationFields, and a payroll record (a
// payslip.* or payroll_run.* event, a payroll entity, an object under a
// "payslip" or "payroll_run" key) loses its amounts and totals. So does what
// was made of a payroll record: its posting, its approval, a notice about it.
func OutboundEventPayload(eventType string, payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	t := strings.ToLower(strings.TrimSpace(eventType))
	return outboundMap(payload, outboundContext{
		employee: strings.HasPrefix(t, "employee."),
		payroll:  strings.HasPrefix(t, "payslip.") || strings.HasPrefix(t, "payroll_run.") || strings.HasPrefix(t, "payroll."),
	})
}

func outboundMap(m map[string]any, in outboundContext) map[string]any {
	for _, k := range []string{"entity_type", "entity_name", "entity", "reference_type", "record_type", "about_type"} {
		if s, ok := m[k].(string); ok {
			switch name := NormalizeEntity(s); {
			case name == "employee", name == "employeechange":
				in.employee = true
			case outboundPayrollEntities[name]:
				in.payroll = true
			}
		}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		nk := outboundKey(k)
		// Fields a company added to its employees hold what it likes about a
		// person, so none of them leaves unchecked.
		if in.employee && k == "custom_fields" {
			continue
		}
		if isOutboundSecret(k, nk) || outboundPayKeys[nk] ||
			(in.employee && outboundEmployeeKeys[nk]) || (in.payroll && outboundPayrollKeys[nk]) {
			continue
		}
		next := in
		switch nk {
		case "employee", "employees":
			next.employee = true
		case "payslip", "payslips", "payrollrun", "payrollruns", "paysliplines", "lines":
			next.payroll = in.payroll || nk != "lines"
		}
		out[k] = outboundValue(v, next)
	}
	return out
}

func outboundValue(v any, in outboundContext) any {
	switch t := v.(type) {
	case map[string]any:
		return outboundMap(t, in)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = outboundValue(item, in)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(t))
		for i, item := range t {
			out[i] = outboundMap(item, in)
		}
		return out
	default:
		return v
	}
}

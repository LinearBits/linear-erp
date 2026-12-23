package entitypolicy

// EmployeeCompensationFields are the pay, bank and government-id fields of an
// employee record. Many roles can view the staff directory; only holders of
// employeecompensation:view see these on others' records (each employee sees
// their own), and only holders of employeecompensation:edit set them. The pay
// basis (salary_type) is one of them: it decides how the salary is read
// (monthly, a twelfth of an annual figure, or the hourly rate).
var EmployeeCompensationFields = []string{
	"salary", "salary_type", "hourly_rate", "overtime_pay", "bank_account_number", "bank_name", "social_security_number", "tax_id",
}

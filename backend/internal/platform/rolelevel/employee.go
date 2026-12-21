package rolelevel

// Employee is somebody on the staff list with nothing to run in the ERP: they
// see their own hours, shifts, leave and payslips, and no company records.
const Employee = "employee"

// The generated catalog does not list the role yet. It ranks with viewer, so
// everybody who may invite a viewer may invite an employee.
func init() {
	if _, listed := generatedRoleHierarchy[Employee]; !listed {
		generatedRoleHierarchy[Employee] = generatedRoleHierarchy["viewer"]
	}
}

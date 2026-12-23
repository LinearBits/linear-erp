package plugincaps

import "strings"

// CostSource says where a posting comes from. Finance turns it into the cost
// center of the ledger lines, the first of these that names one: the cost
// center a person chose, the department (or the employee's), the till, the
// warehouse the till stands in, the warehouse. A posting that names none of
// them is unassigned.
type CostSource struct {
	CostCenterID string `json:"cost_center_id,omitempty"`
	DepartmentID string `json:"department_id,omitempty"`
	EmployeeID   string `json:"employee_id,omitempty"`
	RegisterID   string `json:"register_id,omitempty"`
	WarehouseID  string `json:"warehouse_id,omitempty"`
	// Reverses is the dedupe key of the journal this one undoes. The reversal
	// takes that journal's lines, so each amount leaves the cost center it was
	// booked to even when a default has changed since.
	Reverses string `json:"reverses,omitempty"`
	// Follows is the dedupe key of the journal this one gives back a part of.
	// It goes to that journal's cost center, or to none when that has none; the
	// rest of the source counts only when that journal was not posted.
	Follows string `json:"follows,omitempty"`
}

// OneWarehouse is the warehouse all of ids name, or "" when they differ: a
// posting over several warehouses belongs to none of them.
func OneWarehouse(ids ...string) string {
	one := ""
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || (one != "" && id != one) {
			return ""
		}
		one = id
	}
	return one
}

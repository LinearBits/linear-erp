package seed

import (
	"encoding/json"
	"fmt"
	"os"
)

func validateUserEmployeeLinks(seedDataDir, profile string) error {
	if profile == "" {
		profile = DefaultSeedProfile
	}
	users, err := loadAllUsers(seedDataDir, profile)
	if err != nil {
		return fmt.Errorf("users.json: %w", err)
	}

	employeesData, err := readMergedFile(seedDataDir, profile, "hr/employees.json")
	if err != nil {
		if os.IsNotExist(err) {
			// If users reference employee_id then employees.json is required.
			for i, u := range users {
				if eid := strVal(u["employee_id"]); eid != "" {
					return fmt.Errorf(
						"users.json: user at index %d (id=%s) references employee_id %q but employees.json is missing",
						i,
						strVal(u["id"]),
						eid,
					)
				}
			}
			return nil
		}
		return fmt.Errorf("employees.json: read: %w", err)
	}
	var employees []map[string]any
	if err := json.Unmarshal(employeesData, &employees); err != nil {
		return fmt.Errorf("employees.json: invalid JSON: %w", err)
	}

	userByID := make(map[string]map[string]any, len(users))
	for _, u := range users {
		uid := strVal(u["id"])
		if uid != "" {
			userByID[uid] = u
		}
	}
	employeeByID := make(map[string]map[string]any, len(employees))
	employeesByUserID := make(map[string][]string)
	employeeIDByUserCompany := make(map[string]string)
	for i, e := range employees {
		eid := strVal(e["id"])
		if eid == "" {
			return fmt.Errorf("employees.json: item at index %d: required field %q is missing or empty", i, "id")
		}
		employeeByID[eid] = e
		if uid := strVal(e["user_id"]); uid != "" {
			employeesByUserID[uid] = append(employeesByUserID[uid], eid)
			if _, ok := userByID[uid]; !ok {
				// Outside development, an employee whose account is a
				// development-only fixture is seeded without its account.
				if devOnly, err := developmentOnlyUser(seedDataDir, profile, uid); err != nil {
					return err
				} else if devOnly {
					continue
				}
				return fmt.Errorf(
					"employees.json: item at index %d (id=%s): user_id %q not found in users.json",
					i,
					eid,
					uid,
				)
			}
			if cid := strVal(e["company_id"]); cid != "" {
				k := uid + "\x00" + cid
				if prev, dup := employeeIDByUserCompany[k]; dup {
					return fmt.Errorf(
						"employees.json: duplicate employment for user_id %q at company_id %q (employees %q and %q)",
						uid,
						cid,
						prev,
						eid,
					)
				}
				employeeIDByUserCompany[k] = eid
			}
		}
	}

	for i, u := range users {
		uid := strVal(u["id"])
		eid := strVal(u["employee_id"])
		if eid == "" {
			continue
		}
		emp, ok := employeeByID[eid]
		if !ok {
			return fmt.Errorf(
				"users.json: user at index %d (id=%s): employee_id %q not found in employees.json",
				i,
				uid,
				eid,
			)
		}
		if defaultCompanyID := strVal(u["default_company_id"]); defaultCompanyID != "" &&
			strVal(emp["company_id"]) != defaultCompanyID {
			return fmt.Errorf("users.json: user at index %d (id=%s): employee_id %q belongs to a different company than default_company_id %q", i, uid, eid, defaultCompanyID)
		}
		empUserID := strVal(emp["user_id"])
		if empUserID == "" {
			return fmt.Errorf(
				"users.json: user at index %d (id=%s): employee_id %q is not linked back via employees.user_id",
				i,
				uid,
				eid,
			)
		}
		if empUserID != uid {
			return fmt.Errorf(
				"users.json: user at index %d (id=%s): employee_id %q belongs to user_id %q in employees.json",
				i,
				uid,
				eid,
				empUserID,
			)
		}
	}

	usersByEmployeeID := make(map[string]string)
	for _, u := range users {
		uid := strVal(u["id"])
		eid := strVal(u["employee_id"])
		if uid == "" || eid == "" {
			continue
		}
		if priorUID, exists := usersByEmployeeID[eid]; exists && priorUID != uid {
			return fmt.Errorf("users.json: employee_id %q is linked to multiple users %q and %q", eid, priorUID, uid)
		}
		usersByEmployeeID[eid] = uid
	}

	for uid, employeeIDs := range employeesByUserID {
		if len(employeeIDs) > 1 {
			for _, eid := range employeeIDs {
				if strVal(employeeByID[eid]["company_id"]) == "" {
					return fmt.Errorf(
						"employees.json: user_id %q is linked to multiple employees %v; each record needs a distinct company_id",
						uid,
						employeeIDs,
					)
				}
			}
		}
		userEmployeeID := strVal(userByID[uid]["employee_id"])
		if userEmployeeID == "" {
			continue
		}
		found := false
		for _, eid := range employeeIDs {
			if eid == userEmployeeID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf(
				"employees.json: user_id %q maps to employees %v, but users.json has employee_id %q",
				uid,
				employeeIDs,
				userEmployeeID,
			)
		}
	}

	return nil
}

type hrEmployeeRefCheck struct {
	filename string
	fields   []string
}

// validateHRCompanyEmployeeRefs ensures HR seed rows reference employees from the same company
// and that merged attendance rows do not violate the DB unique (employee_id, work_date) constraint.
func validateHRCompanyEmployeeRefs(seedDataDir, profile string) error {
	if profile == "" {
		profile = DefaultSeedProfile
	}

	employeesData, err := readMergedFile(seedDataDir, profile, "hr/employees.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("hr/employees.json: read: %w", err)
	}
	var employees []map[string]any
	if err := json.Unmarshal(employeesData, &employees); err != nil {
		return fmt.Errorf("hr/employees.json: invalid JSON: %w", err)
	}
	employeeCompany := make(map[string]string, len(employees))
	for i, e := range employees {
		eid := strVal(e["id"])
		if eid == "" {
			return fmt.Errorf("hr/employees.json: item at index %d: required field %q is missing or empty", i, "id")
		}
		employeeCompany[eid] = strVal(e["company_id"])
	}

	checks := []hrEmployeeRefCheck{
		{filename: "hr/attendance.json", fields: []string{"employee_id"}},
		{filename: "hr/leave_balances.json", fields: []string{"employee_id"}},
		{filename: "hr/leave_requests.json", fields: []string{"employee_id", "approved_by"}},
		{filename: "hr/payslips.json", fields: []string{"employee_id"}},
		{filename: "finance/fiscal_periods.json", fields: []string{"closed_by"}},
		{filename: "inventory/purchase_orders.json", fields: []string{"approved_by"}},
		{filename: "inventory/landed_costs.json", fields: []string{"created_by_id"}},
	}
	for _, check := range checks {
		if err := validateEmployeeRefsSameCompany(seedDataDir, profile, check.filename, check.fields, employeeCompany); err != nil {
			return err
		}
	}

	return validateAttendanceNaturalKeyUniqueness(seedDataDir, profile)
}

func validateEmployeeRefsSameCompany(
	seedDataDir, profile, filename string,
	fields []string,
	employeeCompany map[string]string,
) error {
	data, err := readMergedFile(seedDataDir, profile, filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", filename, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("%s: invalid JSON: %w", filename, err)
	}
	for i, item := range items {
		rowID := strVal(item["id"])
		rowCompany := strVal(item["company_id"])
		for _, field := range fields {
			eid := strVal(item[field])
			if eid == "" {
				continue
			}
			empCompany, ok := employeeCompany[eid]
			if !ok {
				return fmt.Errorf(
					"%s: item at index %d (id=%s): %s %q not found in hr/employees.json",
					filename,
					i,
					rowID,
					field,
					eid,
				)
			}
			if rowCompany != "" && empCompany != "" && empCompany != rowCompany {
				return fmt.Errorf(
					"%s: item at index %d (id=%s): %s %q belongs to company %q but row company_id is %q",
					filename,
					i,
					rowID,
					field,
					eid,
					empCompany,
					rowCompany,
				)
			}
		}
	}
	return nil
}

func validateAttendanceNaturalKeyUniqueness(seedDataDir, profile string) error {
	data, err := readMergedFile(seedDataDir, profile, "hr/attendance.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("hr/attendance.json: read: %w", err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("hr/attendance.json: invalid JSON: %w", err)
	}
	seen := make(map[string]string, len(items))
	for i, item := range items {
		eid := strVal(item["employee_id"])
		workDate := strVal(item["work_date"])
		if eid == "" || workDate == "" {
			continue
		}
		key := eid + "\x00" + workDate
		rowID := strVal(item["id"])
		if prev, dup := seen[key]; dup {
			return fmt.Errorf(
				"hr/attendance.json: duplicate (employee_id, work_date) (%q, %q) at index %d (id=%s); first at id=%s",
				eid,
				workDate,
				i,
				rowID,
				prev,
			)
		}
		seen[key] = rowID
	}
	return nil
}

// developmentOnlyUser is true, outside the development profile, for an
// account only the development profile seeds.
func developmentOnlyUser(seedDataDir, profile, userID string) (bool, error) {
	if isDemoSeedProfile(profile) {
		return false, nil
	}
	devUsers, err := loadAllUsers(seedDataDir, DefaultSeedProfile)
	if err != nil {
		return false, fmt.Errorf("users.json: %w", err)
	}
	for _, u := range devUsers {
		if strVal(u["id"]) == userID {
			return true, nil
		}
	}
	return false, nil
}

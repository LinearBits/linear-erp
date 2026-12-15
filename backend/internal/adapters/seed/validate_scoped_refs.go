package seed

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

type companyScopedSeedReference struct {
	field      string
	targetFile string
}

const (
	loyaltyAccountsFile = "stub/loyalty/loyalty_accounts.json"
	loyaltyLedgersFile  = "stub/loyalty/loyalty_ledgers.json"
	membersFile         = "stub/memberships/members.json"
	membershipTiersFile = "stub/memberships/membership_tiers.json"
	loyaltyProgramsFile = "crm/loyalty_programs.json"
)

func validateLoyaltyProgramContract(seedDataDir, profile string) error {
	programs, err := LoadMergedJSON(seedDataDir, profile, loyaltyProgramsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", loyaltyProgramsFile, err)
	}
	activeByCompany := make(map[string]string)
	for index, program := range programs {
		id := strVal(program["id"])
		if seedScopeKey(program, "id") == "" || strings.TrimSpace(strVal(program["name"])) == "" {
			return fmt.Errorf("%s: item at index %d (id=%s): owner and name are required", loyaltyProgramsFile, index, id)
		}
		status := strVal(program["status"])
		if status != "draft" && status != "active" && status != "inactive" {
			return fmt.Errorf("%s: item at index %d (id=%s): invalid status %q", loyaltyProgramsFile, index, id, status)
		}
		active, ok := program["is_active"].(bool)
		if !ok || active != (status == "active") {
			return fmt.Errorf("%s: item at index %d (id=%s): is_active must match status", loyaltyProgramsFile, index, id)
		}
		for _, field := range []string{"points_per_unit", "redemption_rate"} {
			if raw, present := program[field]; present && raw != nil {
				value, numberOK := requiredLedgerNumber(program, field)
				if !numberOK || value < 0 {
					return fmt.Errorf("%s: item at index %d (id=%s): %s must be nonnegative", loyaltyProgramsFile, index, id, field)
				}
			}
		}
		if status == "active" && program["deleted_at"] == nil && program["archived"] != true {
			owner := strVal(program["tenant_id"]) + "\x00" + strVal(program["company_id"])
			if first, exists := activeByCompany[owner]; exists {
				return fmt.Errorf("%s: active programs %s and %s share one company", loyaltyProgramsFile, first, id)
			}
			activeByCompany[owner] = id
		}
	}
	return nil
}

func validateMemberCompanyRefs(seedDataDir, profile string) error {
	if err := validateCompanyScopedSeedReferences(seedDataDir, profile, membersFile, []companyScopedSeedReference{
		{field: "customer_id", targetFile: "crm/customers.json"},
		{field: "membership_tier_id", targetFile: membershipTiersFile},
	}); err != nil {
		return err
	}
	members, err := LoadMergedJSON(seedDataDir, profile, membersFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", membersFile, err)
	}
	seenNumbers := make(map[string]struct{}, len(members))
	for index, member := range members {
		if seedScopeKey(member, "customer_id") == "" {
			return fmt.Errorf("%s: item at index %d (id=%s): tenant_id, company_id, and customer_id are required", membersFile, index, strVal(member["id"]))
		}
		number, hasNumber := member["member_number"]
		if !hasNumber || number == nil {
			continue
		}
		trimmed := strings.TrimSpace(strVal(number))
		if trimmed == "" {
			return fmt.Errorf("%s: item at index %d (id=%s): member_number cannot be blank", membersFile, index, strVal(member["id"]))
		}
		key := strVal(member["tenant_id"]) + "\x00" + strVal(member["company_id"]) + "\x00" + strings.ToUpper(trimmed)
		if _, exists := seenNumbers[key]; exists {
			return fmt.Errorf("%s: item at index %d (id=%s): duplicate member_number %q", membersFile, index, strVal(member["id"]), trimmed)
		}
		seenNumbers[key] = struct{}{}
	}
	return nil
}

// validateLoyaltyCompanyRefs keeps loyalty accounts and ledger rows on their
// own company's customers and accounts.
func validateLoyaltyCompanyRefs(seedDataDir, profile string) error {
	if err := validateCompanyScopedSeedReferences(seedDataDir, profile, loyaltyAccountsFile, []companyScopedSeedReference{
		{field: "customer_id", targetFile: "crm/customers.json"},
	}); err != nil {
		return err
	}
	return validateCompanyScopedSeedReferences(seedDataDir, profile, loyaltyLedgersFile, []companyScopedSeedReference{
		{field: "customer_id", targetFile: "crm/customers.json"},
		{field: "account_id", targetFile: loyaltyAccountsFile},
	})
}

func validateLoyaltyEntryContract(seedDataDir, profile string) error {
	accounts, err := LoadMergedJSON(seedDataDir, profile, loyaltyAccountsFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%s: read: %w", loyaltyAccountsFile, err)
	}
	ledgers, err := LoadMergedJSON(seedDataDir, profile, loyaltyLedgersFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%s: read: %w", loyaltyLedgersFile, err)
	}

	customersByAccount := make(map[string]string, len(accounts))
	for index, account := range accounts {
		accountKey := seedScopeKey(account, "id")
		if accountKey == "" {
			return fmt.Errorf("%s: item at index %d: id, tenant_id, and company_id are required", loyaltyAccountsFile, index)
		}
		customerID := strings.TrimSpace(strVal(account["customer_id"]))
		if customerID == "" {
			return fmt.Errorf("%s: item at index %d: customer_id is required", loyaltyAccountsFile, index)
		}
		status := strVal(account["status"])
		if status != "active" && status != "inactive" && status != "suspended" {
			return fmt.Errorf("%s: item at index %d: invalid account status %q", loyaltyAccountsFile, index, status)
		}
		for _, field := range []string{"total_points", "total_earned", "total_redeemed"} {
			value, ok := requiredLedgerNumber(account, field)
			if !ok || value < 0 {
				return fmt.Errorf("%s: item at index %d: %s must be a nonnegative number", loyaltyAccountsFile, index, field)
			}
		}
		customersByAccount[accountKey] = customerID
	}

	seenReferences := make(map[string]struct{}, len(ledgers))
	for index, ledger := range ledgers {
		entryID := strVal(ledger["id"])
		entryError := func(message string) error {
			return fmt.Errorf("%s: item at index %d (id=%s): %s", loyaltyLedgersFile, index, entryID, message)
		}
		customerID := strings.TrimSpace(strVal(ledger["customer_id"]))
		if seedScopeKey(ledger, "customer_id") == "" {
			return entryError("tenant_id, company_id, and customer_id are required")
		}
		accountID := strings.TrimSpace(strVal(ledger["account_id"]))
		txType := strVal(ledger["transaction_type"])
		points, pointsOK := requiredLedgerNumber(ledger, "points")
		balance, balanceOK := requiredLedgerNumber(ledger, "balance_after")
		if customerID == "" || !pointsOK || !balanceOK || balance < 0 {
			return entryError("customer_id, points, and nonnegative balance_after are required")
		}
		if accountID == "" {
			if txType != "VOID" || points != 0 {
				return entryError("only a zero-point VOID marker may omit account_id")
			}
		} else if owner, ok := customersByAccount[seedScopeKey(ledger, "account_id")]; !ok || owner != customerID {
			return entryError("account_id must belong to the ledger customer in the same company")
		}
		switch txType {
		case "EARN", "RETURN_RESTORE":
			if points <= 0 {
				return entryError(txType + " points must be positive")
			}
		case "REDEEM":
			if points >= 0 {
				return entryError("REDEEM points must be negative")
			}
		case "RETURN":
			if points > 0 {
				return entryError("RETURN points cannot be positive")
			}
		case "VOID":
		default:
			return entryError("unsupported transaction_type " + txType)
		}
		referenceType := strings.TrimSpace(strVal(ledger["reference_type"]))
		referenceID := strings.TrimSpace(strVal(ledger["reference_id"]))
		if referenceType == "" || referenceID == "" {
			return entryError("reference_type and reference_id are required")
		}
		referenceKey := seedScopeKey(ledger, "customer_id") + "\x00" + txType + "\x00" + strings.ToUpper(referenceType) + "\x00" + referenceID
		if _, exists := seenReferences[referenceKey]; exists {
			return entryError("duplicate logical loyalty reference")
		}
		seenReferences[referenceKey] = struct{}{}
	}
	return nil
}

// validateLoyaltyLedgerContinuity checks each account's ledger in time order:
// every balance_after is the previous one plus the row's points, and the last
// one is the account's total_points.
func validateLoyaltyLedgerContinuity(seedDataDir, profile string) error {
	ledgers, err := LoadMergedJSON(seedDataDir, profile, loyaltyLedgersFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", loyaltyLedgersFile, err)
	}
	accounts, err := LoadMergedJSON(seedDataDir, profile, loyaltyAccountsFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%s: read: %w", loyaltyAccountsFile, err)
	}

	type ledgerEntry struct {
		index  int
		at     time.Time
		record map[string]any
	}
	groups := make(map[string][]ledgerEntry)
	for index, record := range ledgers {
		key := seedScopeKey(record, "account_id")
		if key == "" {
			return fmt.Errorf("%s: item at index %d (id=%s): account_id is required", loyaltyLedgersFile, index, strVal(record["id"]))
		}
		at, parseErr := loyaltyLedgerTimestamp(record)
		if parseErr != nil {
			return fmt.Errorf("%s: item at index %d (id=%s): %w", loyaltyLedgersFile, index, strVal(record["id"]), parseErr)
		}
		groups[key] = append(groups[key], ledgerEntry{index: index, at: at, record: record})
	}
	finals := make(map[string]float64, len(groups))
	for key, entries := range groups {
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].at.Equal(entries[j].at) {
				return strVal(entries[i].record["id"]) < strVal(entries[j].record["id"])
			}
			return entries[i].at.Before(entries[j].at)
		})
		var balance float64
		for _, entry := range entries {
			points, pointsOK := requiredLedgerNumber(entry.record, "points")
			after, afterOK := requiredLedgerNumber(entry.record, "balance_after")
			if !pointsOK || !afterOK {
				return fmt.Errorf("%s: item at index %d (id=%s): points and balance_after must be numeric", loyaltyLedgersFile, entry.index, strVal(entry.record["id"]))
			}
			if math.Abs(after-(balance+points)) > 1e-9 {
				return fmt.Errorf("%s: item at index %d (id=%s): balance_after %.2f does not continue the prior balance %.2f + points %.2f",
					loyaltyLedgersFile, entry.index, strVal(entry.record["id"]), after, balance, points)
			}
			balance = after
		}
		finals[key] = balance
	}
	for index, account := range accounts {
		total, ok := requiredLedgerNumber(account, "total_points")
		if !ok {
			return fmt.Errorf("%s: item at index %d (id=%s): total_points must be numeric", loyaltyAccountsFile, index, strVal(account["id"]))
		}
		if math.Abs(total-finals[seedScopeKey(account, "id")]) > 1e-9 {
			return fmt.Errorf("%s: item at index %d (id=%s): total_points %.2f does not match its ledger balance %.2f",
				loyaltyAccountsFile, index, strVal(account["id"]), total, finals[seedScopeKey(account, "id")])
		}
	}
	return nil
}

// validateLoyaltyCustomerBalances checks customers.loyalty_points, the read
// copy of the customer's loyalty account, against the account.
func validateLoyaltyCustomerBalances(seedDataDir, profile string) error {
	accounts, err := LoadMergedJSON(seedDataDir, profile, loyaltyAccountsFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%s: read: %w", loyaltyAccountsFile, err)
	}
	customers, err := LoadMergedJSON(seedDataDir, profile, "crm/customers.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("crm/customers.json: read: %w", err)
	}
	points := make(map[string]float64, len(accounts))
	for index, account := range accounts {
		total, ok := requiredLedgerNumber(account, "total_points")
		if !ok {
			return fmt.Errorf("%s: item at index %d (id=%s): total_points must be numeric", loyaltyAccountsFile, index, strVal(account["id"]))
		}
		points[seedScopeKey(account, "customer_id")] = total
	}
	for index, customer := range customers {
		have, _ := floatVal(customer["loyalty_points"])
		if want := points[seedScopeKey(customer, "id")]; math.Abs(have-want) > 1e-9 {
			return fmt.Errorf("crm/customers.json: item at index %d (id=%s): loyalty_points %.2f does not match the loyalty account's %.2f",
				index, strVal(customer["id"]), have, want)
		}
	}
	return nil
}

func loyaltyLedgerTimestamp(record map[string]any) (time.Time, error) {
	timestamp := strVal(record["created_at"])
	at, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid ledger timestamp %q", timestamp)
	}
	return at, nil
}

func requiredLedgerNumber(record map[string]any, field string) (float64, bool) {
	raw, exists := record[field]
	if !exists || raw == nil {
		return 0, false
	}
	return floatVal(raw)
}

func validateCompanyScopedSeedReferences(
	seedDataDir, profile, sourceFile string,
	references []companyScopedSeedReference,
) error {
	records, err := LoadMergedJSON(seedDataDir, profile, sourceFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", sourceFile, err)
	}

	targetScopes := make(map[string]map[string]struct{}, len(references))
	for _, reference := range references {
		if _, loaded := targetScopes[reference.targetFile]; loaded {
			continue
		}
		targets, loadErr := LoadMergedJSON(seedDataDir, profile, reference.targetFile)
		if loadErr != nil && !os.IsNotExist(loadErr) {
			return fmt.Errorf("%s: read: %w", reference.targetFile, loadErr)
		}
		scopes := make(map[string]struct{}, len(targets))
		for _, target := range targets {
			if key := seedScopeKey(target, "id"); key != "" {
				scopes[key] = struct{}{}
			}
		}
		targetScopes[reference.targetFile] = scopes
	}

	for index, record := range records {
		for _, reference := range references {
			referenceID := strVal(record[reference.field])
			if referenceID == "" {
				continue
			}
			if _, exists := targetScopes[reference.targetFile][seedScopeKey(record, reference.field)]; exists {
				continue
			}
			return fmt.Errorf(
				"%s: item at index %d (id=%s): %s %q does not resolve in tenant_id %q company_id %q via %s",
				sourceFile,
				index,
				strVal(record["id"]),
				reference.field,
				referenceID,
				strVal(record["tenant_id"]),
				strVal(record["company_id"]),
				reference.targetFile,
			)
		}
	}

	return nil
}

func seedScopeKey(record map[string]any, idField string) string {
	tenantID := strVal(record["tenant_id"])
	companyID := strVal(record["company_id"])
	id := strVal(record[idField])
	if tenantID == "" || companyID == "" || id == "" {
		return ""
	}
	return tenantID + "\x00" + companyID + "\x00" + id
}

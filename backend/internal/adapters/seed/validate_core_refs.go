package seed

func validateSeedReferentialIntegrity(seedDataDir, profile string) error {
	if err := validateTenantModulesRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateNoDuplicateIDs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateCrossFileRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateUserEmployeeLinks(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateHRCompanyEmployeeRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateTenantModulesTenantCompanyRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateCoreEntityRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateDocumentVersionScope(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateCompanySeedRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePOSSessionRegisters(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePOSCashReturnRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePOSReconstructedTenders(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePOSReconciledCloses(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePOSLedgerSaleRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateFinanceTypedReferences(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateJournalAccountLabels(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateTypedOperationalReferences(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateSalesDocumentCustomers(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateLoyaltyCompanyRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateLoyaltyEntryContract(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateLoyaltyLedgerContinuity(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateLoyaltyCustomerBalances(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateLoyaltyProgramContract(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateMemberCompanyRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePaymentSeedContract(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateGiftCardSeedContract(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateInvoicesAndPayments(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateReturnsAndCash(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateSessionVarianceAccounting(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateReturnSeedContract(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateCashTransactionReasonsRefs(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateDecisionTableLogicKeys(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateWorkflowLogicKeys(seedDataDir, profile); err != nil {
		return err
	}
	if err := validatePlatformWorkflowTemplates(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateTenantLogicTemplates(seedDataDir, profile); err != nil {
		return err
	}
	return validateTenantWorkflowTemplates(seedDataDir, profile)
}

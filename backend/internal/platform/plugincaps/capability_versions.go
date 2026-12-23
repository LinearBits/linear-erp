package plugincaps

// CapabilityVersion records the stable name and semver marker for a capability port.
type CapabilityVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// capabilityVersion is the default semver for all first-party capability contracts.
const capabilityVersion = "1.0.0"

// AllCapabilityVersions returns every registered capability with its version marker.
// Version strings are bumped only on breaking port contract changes. Consumers use
// this catalogue for migration diagnostics, marketplace compatibility checks, and
// boot-time symmetry validation — it is the authoritative list of first-party caps.
func AllCapabilityVersions() []CapabilityVersion {
	names := []string{
		CapInventoryStock,
		CapInvoiceStock,
		CapInvoiceUnits,
		CapSalesOrderStock,
		CapOrderQuotes,
		CapOnlineOrders,
		CapTicketBilling,
		CapBookingBilling,
		CapMembershipBilling,
		CapMembershipTiers,
		CapInventoryLookup,
		CapSalesPolicy,
		CapSalesLoyalty,
		CapSalesPricing,
		CapSalesPromotions,
		CapPromotionsLookup,
		CapSalesLookup,
		CapSalesCheckout,
		CapVisitDeposits,
		CapBookingRefunds,
		CapFinancePost,
		CapJournalRequests,
		CapFinanceLookup,
		CapFinanceReceivables,
		CapDepositHolding,
		CapOrderDeposits,
		CapCurrencyExchange,
		CapTaxCalculation,
		CapCatalogLookup,
		CapCatalogProductSnapshot,
		CapCustomerLookup,
		CapCustomerCredit,
		CapGiftCard,
		CapLoyaltyPoints,
		CapReportsGeneration,
		CapWorkflow,
		CapPOSSessionOps,
		CapAuthorization,
		CapAttachments,
		CapInvoiceEmails,
		CapEInvoices,
		CapUserLookup,
		CapUserWrite,
		CapPOSLookup,
		CapSystemLookup,
		CapHRLookup,
		CapHRCalendar,
		CapHRAttendance,
		CapHRLeaving,
		CapCommissionPayroll,
		CapPurchasingLookup,
		CapPurchasingReceive,
		CapInventoryTracking,
		CapVendorLookup,
		CapWebhooksDelivery,
		CapReturnsProcess,
		CapReturnSettlement,
		CapOIDCConfig,
		CapAuthService,
		CapAI,
		CapBudgeting,
		CapSalesReporting,
		CapFinanceDocuments,
		CapInventoryLowStock,
		CapInventoryReorder,
		CapCatalogProductReads,
		CapPurchasingCommitments,
		CapForecastProductMove,
		CapPOSRegisters,
		CapPOSPinLocks,
		CapHRAccounts,
		CapHRTillStaff,
		CapHRTillClock,
		CapInventoryProvisioning,
		CapPOSProvisioning,
		CapFinanceProvisioning,
		CapTaxProvisioning,
		CapPayrollPayslips,
		CapWorkflowOwner,
		CapCustomerSignup,
		CapCustomerLoyaltyMirror,
		CapCollectionContacts,
		CapInvoiceContacts,
		CapQuotationDrafts,
		CapCustomerSegments,
		CapCompanyActing,
		CapCatalogStockFacts,
		CapCustomerPapers,
		CapCustomerPoints,
		CapCustomerTickets,
	}
	out := make([]CapabilityVersion, len(names))
	for i, name := range names {
		out[i] = CapabilityVersion{Name: name, Version: capabilityVersion}
	}
	return out
}

// CapabilityVersionFor returns the version marker for a capability name, or empty when unknown.
func CapabilityVersionFor(name string) string {
	for _, cv := range AllCapabilityVersions() {
		if cv.Name == name {
			return cv.Version
		}
	}
	return ""
}

// IsKnownCapability reports whether name is registered in the first-party
// capability catalog (AllCapabilityVersions). Optional cross-suite Uses edges
// rely on this so selective builds can omit a capability's provider suite while
// still catching typos like "nobody.provides" at boot.
func IsKnownCapability(name string) bool {
	return CapabilityVersionFor(name) != ""
}

package plugincaps

import (
	"strings"
	"testing"
)

func TestAllCapabilityVersions_CoversAllCapConstants(t *testing.T) {
	catalogue := make(map[string]struct{})
	for _, cv := range AllCapabilityVersions() {
		catalogue[cv.Name] = struct{}{}
	}

	var missing []string
	for name := range allCapConstantValues() {
		if _, ok := catalogue[name]; !ok {
			missing = append(missing, name)
		}
	}
	for name := range catalogue {
		if _, ok := allCapConstantValues()[name]; !ok {
			t.Errorf("AllCapabilityVersions lists %q with no matching Cap* constant", name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("Cap* constants missing from AllCapabilityVersions: %v", missing)
	}
}

func allCapConstantValues() map[string]struct{} {
	names := []string{
		CapInventoryStock,
		CapInvoiceStock,
		CapInvoiceUnits,
		CapSalesOrderStock,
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
		CapOrderQuotes,
		CapOnlineOrders,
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
		CapOIDCConfig,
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
		CapAttachments,
		CapInvoiceEmails,
		CapCustomerPapers,
		CapCustomerPoints,
		CapCustomerTickets,
		CapEInvoices,
	}
	out := make(map[string]struct{}, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		out[n] = struct{}{}
	}
	return out
}

package finance

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var financeManifest = pluginkit.New("finance").
	Title("Finance").
	Description("Journal entries, including ones that repeat or reverse themselves, accounts receivable/payable, payments, transfers between own accounts, invoices and payments between the companies of one workspace, electronic invoices, bank reconciliation, budgets, opening balances, tax returns with their filing, payment and refund, and tax withheld from suppliers and by customers.").
	MountAtRoot().
	EnabledByDefault().
	Provides(
		pluginkit.Capability(plugincaps.CapFinancePost),
		pluginkit.Capability(plugincaps.CapFinanceProvisioning),
		// Other suites' journals, posted now or kept and retried.
		pluginkit.Capability(plugincaps.CapJournalRequests),
		pluginkit.Capability(plugincaps.CapCurrencyExchange),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapFinanceReceivables),
		// Money taken before the sale, held for the document it was paid for.
		pluginkit.Capability(plugincaps.CapDepositHolding),
		pluginkit.Capability(plugincaps.CapOrderDeposits),
		pluginkit.Capability(plugincaps.CapFinanceDocuments),
		// The units an issued invoice moved, when they were named afterwards.
		pluginkit.Capability(plugincaps.CapInvoiceUnits),
		// The electronic form of an invoice, for the email it goes out with.
		pluginkit.Capability(plugincaps.CapEInvoices),
	).
	Requires(
		// Invoices are taxed by the intra-suite tax engine.
		pluginkit.Capability(plugincaps.CapTaxCalculation),
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		// Expenses and bills are checked against budgets when the Budgeting app is on.
		pluginkit.Capability(plugincaps.CapBudgeting),
		// A receipt kept with an expense counts for the receipt rule.
		pluginkit.Capability(plugincaps.CapAttachments),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		// An issued web sales invoice ships its goods when supply/inventory is enabled.
		pluginkit.Capability(plugincaps.CapInvoiceStock),
		pluginkit.Capability(plugincaps.CapPOSSessionOps),
		// A till's postings go to the cost center of the warehouse it stands in.
		pluginkit.Capability(plugincaps.CapPOSRegisters),
		// A customer statement numbers its return credits from sales.
		pluginkit.Capability(plugincaps.CapSalesReporting),
		// The company's own discount rule decides on an invoice without an order.
		pluginkit.Capability(plugincaps.CapSalesPolicy),
		// A sales order's stock holds follow its invoices (issued, voided).
		pluginkit.Capability(plugincaps.CapSalesOrderStock),
		// An invoice of a ticket type, a booking or a membership bills it with that app.
		pluginkit.Capability(plugincaps.CapTicketBilling),
		pluginkit.Capability(plugincaps.CapBookingBilling),
		pluginkit.Capability(plugincaps.CapMembershipBilling),
		// Calls and promises about late payment are kept in the customer's log.
		pluginkit.Capability(plugincaps.CapCollectionContacts),
		// Statements and reminders go to the people who get the invoices.
		pluginkit.Capability(plugincaps.CapInvoiceContacts),
		// What a person may do in another company of the workspace.
		pluginkit.Capability(plugincaps.CapCompanyActing),
	).
	CatalogStatus("production").
	Subscribes("company.provisioned", "finance.journal_post_requested", "finance.journal_reverse_requested").
	// A deferred journal request that posted, for the suite that asked for it.
	Publishes(string(EventJournalRequestPosted)).
	PermSet("journalentry").
	PermSet("payment").
	// applyCreditNote is invoice:edit; getOpenItems is invoice:view.
	Perm("invoice", "view", "create", "edit").
	PermSet("account").
	PermSet("budget").
	PermSet("fixedasset").
	Perm("currency", "view", "edit").
	Perm("sale", "view").
	Perm("report", "view").
	PermSet("exchangerate").
	Perm("costcenter", "view", "edit").
	// Posting into a soft-closed (status "closed") fiscal period.
	Perm("fiscalperiod", "admin").
	Perm("accounts_payable", "edit").
	Perm("goodsreceipt", "create", "edit").
	Perm("stockadjustment", "edit").
	Perm("tax", "view").
	Perm("taxreport", "view", "edit").
	// recordPettyCashExpense pays from the POS drawer.
	Perm("cashmovement", "create").
	// Filing an expense is expense:edit; approving, rejecting and reimbursing
	// one is expense:approve.
	Perm("expense", "view", "create", "edit", "export", "approve").
	// Journals and invoices are not generically voidable: the generic void skips
	// the period check and the ledger reversal their status update performs.
	EntityWithListPolicy("journalentry", "journals", pluginkit.FlagStandardIsolation, []string{
		"journal_date", "is_recurring",
	}, []string{"journal_date"}).
	// postJournal posts a draft. reverseJournal marks a posted journal reversed.
	// A generic write may keep a draft, cancel it, or void a manual posted
	// journal while its period is open. cancelled is stored.
	// postJournal posts a draft, or routes it to its journal_entry approval
	// chain (pending) whose decision posts it or returns it to draft.
	WithEntityLifecycle([]string{"draft", "pending", "posted", "voided", "reversed", "cancelled"}, "draft", []string{"journal_number"},
		pluginkit.StatusTransition{From: "draft", To: "posted"},
		pluginkit.StatusTransition{From: "draft", To: "pending"},
		pluginkit.StatusTransition{From: "pending", To: "posted"},
		pluginkit.StatusTransition{From: "pending", To: "draft"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "posted", To: "voided"},
		pluginkit.StatusTransition{From: "posted", To: "reversed"},
	).
	// A payment is voided only by voidPaymentAccounting, which reverses its
	// journal and invoice application.
	EntityWithListPolicy("payment", "payments", pluginkit.FlagStandardIsolation, []string{
		"customer_id", "paid_at", "reference_id", "reference_type", "direction", "payment_type",
		"payment_account_id",
	}, []string{"paid_at"}).
	// A payment is for an invoice (reference_type "invoice") or on account:
	// the unapplied part is an open credit of the party until it is applied.
	WithEntityLifecycle([]string{"pending", "completed", "failed", "refunded", "cancelled", "voided"}, "pending", []string{"amount"}).
	// Money moved between the company's own accounts; transferFunds and
	// voidFundTransfer write it with its journal.
	EntityWithListPolicy("fundtransfer", "fund_transfers", pluginkit.FlagStandardIsolation, []string{
		"transfer_date", "from_account_id", "to_account_id", "kind",
	}, []string{"transfer_date", "transfer_number", "amount"}).
	WithEntityReadOnly().
	// Which account a statement line with a given text is posted to; the bank
	// reconciliation offers it. The entity's hooks check the accounts.
	EntityWithListPolicy("bankrule", "bank_rules", pluginkit.FlagStandardIsolation, []string{
		"account_id", "direction", "is_active",
	}, []string{"name", "match_text"}).
	WithEntityLifecycle(nil, "", []string{"name", "match_text", "target_account_id"}).
	// Signed-off bank statements; completeBankSignOff and reopenBankSignOff
	// write them.
	EntityWithListPolicy("banksignoff", "bank_sign_offs", pluginkit.FlagStandardIsolation, []string{
		"account_id", "statement_date",
	}, []string{"statement_date", "completed_at"}).
	WithEntityReadOnly().
	// Activation is the is_active flag. chart_of_accounts has no status column.
	// An account with posted entries cannot change its code or type, or be deleted.
	EntityWithListPolicy("account", "chart_of_accounts", pluginkit.FlagStandardIsolation, []string{"account_type", "account_subtype", "is_active"}, []string{"account_code"}).
	WithEntityLifecycle(nil, "", []string{"account_code", "account_name"}).
	// A budget groups the budget lines (budgeting module) of a fiscal year;
	// total_amount is the sum of its lines, kept by the database. Status moves
	// only through approveBudget / closeBudget (budgeting module). Budgets,
	// fixed assets and cost centers are removed by archiving (their pages
	// offer Archive, not Delete).
	EntityWithListPolicy("budget", "budgets", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{"fiscal_year", "status"}, []string{"fiscal_year", "name"}).
	// approveBudget approves a draft or sends it to its budget approval chain
	// (pending), whose decision approves it or returns it to draft.
	WithEntityLifecycle([]string{"draft", "pending", "approved", "closed"}, "draft", []string{"name", "fiscal_year"},
		pluginkit.StatusTransition{From: "draft", To: "approved"},
		pluginkit.StatusTransition{From: "draft", To: "pending"},
		pluginkit.StatusTransition{From: "pending", To: "approved"},
		pluginkit.StatusTransition{From: "pending", To: "draft"},
		pluginkit.StatusTransition{From: "approved", To: "closed"},
	).
	EntityWithListPolicy("fixedasset", "fixed_assets", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, nil, []string{"purchase_date", "category"}).
	// acquireAsset moves draft or a leftover pending asset to active.
	// disposeAsset moves active to disposed. A generic write may only keep a draft.
	WithEntityLifecycle([]string{"draft", "pending", "active", "disposed"}, "draft", []string{"asset_code", "name", "category"},
		pluginkit.StatusTransition{From: "draft", To: "active"},
		pluginkit.StatusTransition{From: "pending", To: "active"},
		pluginkit.StatusTransition{From: "active", To: "disposed"},
	).
	// Ledger lines are written only with their journal (posting functions and
	// journal hooks), so the ledger always balances.
	// The general ledger page lists posted lines by account and date.
	EntityWithListPolicy("transactionledger", "transaction_ledgers", pluginkit.FlagStandardIsolation, []string{
		"transaction_date", "transaction_type", "account_id", "journal_id", "status", "cost_center_id",
	}, []string{"transaction_date", "journal_id", "debit", "credit"}).
	WithEntityReadOnly().
	// Period reports (cost centre spend, the close checklist) read the expenses
	// dated in a range; idx_expenses_status_scope covers status and expense_date.
	EntityWithListPolicy("expense", "expenses", pluginkit.FlagStandardIsolation, []string{"expense_date"}, []string{"expense_date"}).
	// submitExpenseForApproval, approveExpense, rejectExpense, reimburseExpense
	// and cancelExpense move an expense. A generic write may only keep a draft.
	WithEntityLifecycle([]string{"draft", "pending", "approved", "rejected", "paid", "cancelled"}, "draft", []string{"amount", "category"},
		pluginkit.StatusTransition{From: "draft", To: "pending"},
		pluginkit.StatusTransition{From: "pending", To: "approved"},
		pluginkit.StatusTransition{From: "pending", To: "rejected"},
		pluginkit.StatusTransition{From: "approved", To: "paid"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "pending", To: "cancelled"},
	).
	EntityWithListPolicy("costcenter", "cost_centers", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, nil, []string{"code"}).
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"name", "code"}).
	// The rates of tax deducted at source, all entered by the company. One used
	// on a payment is switched off, not deleted.
	EntityWithListPolicy("withholdingtype", "withholding_types", pluginkit.FlagStandardIsolation, []string{"applies_to", "is_active"}, []string{"code", "name"}).
	WithEntityLifecycle(nil, "", []string{"code", "name", "rate", "applies_to"}).
	// Tax returns are generated by the reports module (generateTaxReport), and
	// filed, accepted, paid and reopened by the functions here.
	EntityWithListPolicy("taxreport", "tax_reports", pluginkit.FlagStandardIsolation, []string{"report_type", "period_end", "due_date"}, []string{"period_end", "due_date"}).
	WithEntityReadOnly().
	// Money paid for a filed return or refunded on one (payTaxReturn).
	EntityWithListPolicy("taxpayment", "tax_payments", pluginkit.FlagStandardIsolation, []string{"tax_report_id", "payment_date", "status"}, []string{"payment_date"}).
	WithEntityReadOnly().
	// The balances a company starts from, written by the functions below.
	EntityWithPolicy("openingbalance", "opening_balances", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	EntityWithListPolicy("fiscalperiod", "fiscal_periods", pluginkit.FlagStandardIsolation, nil, []string{"start_date"}).
	WithEntityLifecycle([]string{"open", "closed", "locked"}, "open", []string{"name"},
		pluginkit.StatusTransition{From: "open", To: "closed"},
		pluginkit.StatusTransition{From: "closed", To: "open"},
		pluginkit.StatusTransition{From: "closed", To: "locked"},
	).
	EntityWithListPolicy("invoice", "invoices", pluginkit.FlagStandardIsolation, []string{
		"supplier_id", "customer_id", "invoice_date", "due_at",
		"invoice_number", "invoice_type", "sale_id", "sales_order_id", "sales_rep_id", "credited_invoice_id",
		"supplier_invoice_ref", "is_opening",
	}, []string{"invoice_date", "due_at", "paid_at"}).
	WithEntityLifecycle([]string{"draft", "sent", "partially_paid", "paid", "overdue", "voided", "cancelled"}, "draft", []string{"invoice_number", "total", "customer_id"},
		pluginkit.StatusTransition{From: "draft", To: "sent"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "sent", To: "draft"},
		pluginkit.StatusTransition{From: "sent", To: "cancelled"},
		pluginkit.StatusTransition{From: "sent", To: "paid"},
		pluginkit.StatusTransition{From: "sent", To: "partially_paid"},
		pluginkit.StatusTransition{From: "partially_paid", To: "paid"},
		// An applied credit note (paid or partly) is cancelled: invoiceBeforeVoid
		// gives its applications back first. An invoice with payments applied is
		// refused there until they are voided.
		pluginkit.StatusTransition{From: "partially_paid", To: "cancelled"},
		pluginkit.StatusTransition{From: "paid", To: "cancelled"},
		pluginkit.StatusTransition{From: "overdue", To: "draft"},
		pluginkit.StatusTransition{From: "overdue", To: "sent"},
		pluginkit.StatusTransition{From: "overdue", To: "cancelled"},
		pluginkit.StatusTransition{From: "overdue", To: "partially_paid"},
		pluginkit.StatusTransition{From: "overdue", To: "paid"},
	).
	EntityWithListPolicy("currency", "currencies", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal, []string{"is_active"}, nil).
	WithEntityLifecycle(nil, "", []string{"code", "name"}).
	EntityWithListPolicy("exchangerate", "exchange_rates", pluginkit.FlagStandardIsolation, []string{
		"from_currency", "to_currency", "effective_date",
	}, []string{"effective_date", "from_currency"}).
	WithEntityLifecycle(nil, "", []string{"from_currency", "to_currency", "rate", "effective_date"}).
	Functions(
		"closeFiscalPeriod", "lockFiscalPeriod", "reopenFiscalPeriod",
		"convertCurrency", "getPostingAccounts", "setPostingAccount", "getCostCenterDefaults", "setCostCenterDefault", "postJournal", "reverseJournal",
		"getJournalSchedules", "setJournalRecurrence", "stopJournalRecurrence", "setJournalReversalDate",
		"seedChartOfAccounts",
		"getFinanceMetrics", "getInvoiceMetrics", "revalueForeignCurrency", "importBankStatement", "getBankReconciliation", "matchBankStatementLine", "unmatchBankStatementLine",
		"matchBankStatementLines", "removeBankStatementLines", "getUnsettledCardSales", "settleCardClearing",
		"getOnlinePaymentAttempts", "markOnlinePaymentReviewed",
		"refundOnlineInvoicePayment", "getOnlineRefundJobs", "retryOnlineRefundJob",
		"getBankSignOff", "completeBankSignOff", "reopenBankSignOff",
		"approveExpense", "rejectExpense", "reimburseExpense", "cancelExpense", "recordPettyCashExpense", "recordPaidExpense",
		"voidPaymentAccounting",
		"createSupplierCreditNote", "previewSupplierCreditNote",
		"applyCreditNote", "allocatePayment", "applyPaymentToOpenInvoices", "getSubledgerReconciliation", "getOpenItems",
		"transferFunds", "voidFundTransfer",
		"getSisterCompanies", "setSisterCompany", "getSisterDocument", "getSisterDocuments", "draftSisterBill",
		"getSisterPaymentChoices", "getSisterPayments", "recordSisterPayment", "voidSisterPayment",
		"getEInvoice", "makeEInvoice", "getEInvoiceFile",
		"getRefundableCredit", "refundCredit", "getRevenueSchedule",
		"submitExpenseForApproval",
		"submitTaxReport", "approveTaxReport", "reopenTaxReport", "payTaxReturn", "reverseTaxPayment",
		"getPaymentWithholding", "recordWithholdingCertificate", "getWithholdingReport",
		"previewCollectionNotice", "sendCollectionNotice", "logCollectionContact", "getCollectionHistory",
		"getOpeningBalances", "saveOpeningBalances", "discardOpeningBalances", "postOpeningBalances", "reverseOpeningBalances",
	).
	Routes("/finance").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *FinanceModule) Manifest() pluginkit.Manifest { return financeManifest }

var _ pluginkit.Plugin = (*FinanceModule)(nil)

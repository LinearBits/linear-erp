package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

func RegisterFunctions(registry *functions.Registry, svc Service) {
	if s, ok := svc.(*DefaultService); ok {
		s.actions = registry
	}
	// Closing, reopening and locking a period are finance administration.
	functions.RegisterTyped(registry, "closeFiscalPeriod", svc.CloseFiscalPeriod,
		functions.WithPermission("fiscalperiod", plugincaps.ActionAdmin),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fiscalPeriod", IDKey: "period_id"}))
	functions.RegisterTyped(registry, "reopenFiscalPeriod", svc.ReopenFiscalPeriod,
		functions.WithPermission("fiscalperiod", plugincaps.ActionAdmin),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fiscalPeriod", IDKey: "period_id", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "lockFiscalPeriod", svc.LockFiscalPeriod,
		functions.WithPermission("fiscalperiod", plugincaps.ActionAdmin),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fiscalPeriod", IDKey: "period_id"}))
	// Posting a draft journal is journal authority, like reversing one.
	functions.RegisterTyped(
		registry,
		"postJournal",
		svc.PostJournal,
		functions.WithPermission("journalentry", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "journalEntry", IDKey: "journal_id"}),
	)
	functions.RegisterTyped(
		registry,
		"seedChartOfAccounts",
		svc.SeedChartOfAccounts,
		functions.WithPermission("account", plugincaps.ActionCreate),
	)
	// The posting profile: which account each posting symbol books to.
	functions.RegisterMapFunc(registry, "getPostingAccounts",
		func(ctx context.Context, payload map[string]any) (any, error) {
			return svc.GetPostingAccounts(ctx, payload)
		},
		functions.WithPermission("account", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setPostingAccount", svc.SetPostingAccount,
		functions.WithPermission("account", plugincaps.ActionEdit))
	// The warehouses and tills whose postings go to each cost center.
	functions.RegisterTyped(registry, "getCostCenterDefaults", svc.GetCostCenterDefaults,
		functions.WithPermission("costcenter", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setCostCenterDefault", svc.SetCostCenterDefault,
		functions.WithPermission("costcenter", plugincaps.ActionEdit))
	functions.RegisterTyped(
		registry,
		"reverseJournal",
		svc.ReverseJournal,
		functions.WithPermission("journalentry", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "journalEntry", IDKey: "journal_id", ReasonKey: "reason"}),
	)
	functions.RegisterTyped(registry, "getJournalSchedules", svc.GetJournalSchedules,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithReadOnly())
	// auto_post also needs journalentry:create, checked in the service.
	functions.RegisterTyped(registry, "setJournalRecurrence", svc.SetJournalRecurrence,
		functions.WithPermission("journalentry", plugincaps.ActionEdit),
		functions.WithRecord("JournalEntry", "journal_id"))
	functions.RegisterTyped(registry, "stopJournalRecurrence", svc.StopJournalRecurrence,
		functions.WithPermission("journalentry", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "journalEntry", IDKey: "journal_id"}))
	functions.RegisterTyped(registry, "setJournalReversalDate", svc.SetJournalReversalDate,
		functions.WithPermission("journalentry", plugincaps.ActionCreate),
		functions.WithRecord("JournalEntry", "journal_id"))
	// Invoices and payments are journaled by their own save; voiding a
	// payment reverses its journal and allocations.
	functions.RegisterTyped(
		registry,
		"voidPaymentAccounting",
		svc.VoidPaymentAccounting,
		functions.WithPermission("payment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payment", Verb: "void", IDKey: "payment_id", ReasonKey: "reason"}),
	)
	// Approval accrues the expense (ProcessExpenseAccounting runs inside
	// approveExpense), so there is no separate accrual function.
	functions.RegisterTyped(
		registry,
		"submitExpenseForApproval",
		svc.SubmitExpenseForApproval,
		functions.WithPermission("expense", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "expense", IDKey: "expense_id", Verb: "submit"}),
	)
	// Deciding and paying out an expense is approval authority (managers and
	// accountants), not the expense:edit that files one.
	functions.RegisterTyped(
		registry,
		"approveExpense",
		svc.ApproveExpense,
		functions.WithPermission("expense", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "expense", IDKey: "expense_id"}),
	)
	functions.RegisterTyped(
		registry,
		"rejectExpense",
		svc.RejectExpense,
		functions.WithPermission("expense", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "expense", IDKey: "expense_id", ReasonKey: "reason", ReasonRequired: true}),
	)
	functions.RegisterTyped(
		registry,
		"cancelExpense",
		svc.CancelExpense,
		functions.WithPermission("expense", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "expense", IDKey: "expense_id", ReasonKey: "reason"}),
	)
	functions.RegisterTyped(
		registry,
		"reimburseExpense",
		svc.ReimburseExpense,
		functions.WithPermission("expense", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "expense", IDKey: "expense_id"}),
	)
	// Petty cash from an open POS drawer: the drawer permission, like any
	// cash pay-out.
	functions.RegisterTyped(
		registry,
		"recordPaidExpense",
		svc.RecordPaidExpense,
		functions.WithPermission("expense", plugincaps.ActionApprove),
	)
	functions.RegisterTyped(
		registry,
		"recordPettyCashExpense",
		svc.RecordPettyCashExpense,
		functions.WithPermission("cashmovement", plugincaps.ActionCreate),
	)
	functions.RegisterTyped(
		registry,
		"getFinanceMetrics",
		svc.GetFinanceMetrics,
		functions.WithPermission("report", plugincaps.ActionView),
		functions.WithWholeCompany(),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getInvoiceMetrics",
		svc.GetInvoiceMetrics,
		functions.WithPermission("invoice", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(registry, "createSupplierCreditNote", svc.CreateSupplierCreditNote,
		functions.WithPermission("invoice", plugincaps.ActionCreate),
		functions.WithRecord("Invoice", "bill_id"))
	functions.RegisterTyped(registry, "previewSupplierCreditNote", svc.PreviewSupplierCreditNote,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "applyCreditNote", svc.ApplyCreditNote,
		functions.WithPermission("invoice", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "allocatePayment", svc.AllocatePayment,
		functions.WithPermission("payment", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "applyPaymentToOpenInvoices", svc.ApplyPaymentToOpenInvoices,
		functions.WithPermission("payment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payment", IDKey: "payment_id"}))
	functions.RegisterTyped(registry, "getSubledgerReconciliation", svc.GetSubledgerReconciliation,
		functions.WithPermission("report", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getOpenItems", svc.GetOpenItems,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	// Refunding a credit balance moves money like any outgoing payment.
	functions.RegisterTyped(registry, "getRefundableCredit", svc.GetRefundableCredit,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "refundCredit", svc.RefundCredit,
		functions.WithPermission("payment", plugincaps.ActionCreate))
	// Tax returns: reports generates them, finance files and pays them.
	// Recording the money also needs payment:create, taking it back payment:edit.
	functions.RegisterTyped(registry, "submitTaxReport", svc.SubmitTaxReport,
		functions.WithPermission("taxreport", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "taxReport"}))
	functions.RegisterTyped(registry, "approveTaxReport", svc.ApproveTaxReport,
		functions.WithPermission("taxreport", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "taxReport"}))
	functions.RegisterTyped(registry, "reopenTaxReport", svc.ReopenTaxReport,
		functions.WithPermission("taxreport", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "taxReport", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "payTaxReturn", svc.PayTaxReturn,
		functions.WithPermission("taxreport", plugincaps.ActionEdit), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "getPaymentWithholding", svc.GetPaymentWithholding,
		functions.WithPermission("payment", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "recordWithholdingCertificate", svc.RecordWithholdingCertificate,
		functions.WithPermission("payment", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "getWithholdingReport", svc.GetWithholdingReport,
		functions.WithPermission("taxreport", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "reverseTaxPayment", svc.ReverseTaxPayment,
		functions.WithPermission("taxreport", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "taxPayment", IDKey: "payment_id", ReasonKey: "reason", ReasonRequired: true}))
	// Chasing late payers: reading what is owed is invoice:view, writing to the
	// customer or in their log is invoice:edit.
	functions.RegisterTyped(registry, "previewCollectionNotice", svc.PreviewCollectionNotice,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "sendCollectionNotice", svc.SendCollectionNotice,
		functions.WithPermission("invoice", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithRecord("Customer", "customer_id"))
	functions.RegisterTyped(registry, "logCollectionContact", svc.LogCollectionContact,
		functions.WithPermission("invoice", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithRecord("Customer", "customer_id"))
	functions.RegisterTyped(registry, "getCollectionHistory", svc.GetCollectionHistory,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	// Opening balances: posting the documents among them also needs
	// invoice:create.
	functions.RegisterTyped(registry, "getOpeningBalances", svc.GetOpeningBalances,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveOpeningBalances", svc.SaveOpeningBalances,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "discardOpeningBalances", svc.DiscardOpeningBalances,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "openingBalance"}))
	functions.RegisterTyped(registry, "postOpeningBalances", svc.PostOpeningBalances,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany(),
		functions.WithRecord("OpeningBalance", "id"))
	functions.RegisterTyped(registry, "reverseOpeningBalances", svc.ReverseOpeningBalances,
		functions.WithPermission("journalentry", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "openingBalance", ReasonKey: "reason", ReasonRequired: true}))
	// What deferred invoices still owe as service and what was recognised.
	functions.RegisterTyped(registry, "getRevenueSchedule", svc.GetRevenueSchedule,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "revalueForeignCurrency", svc.RevalueForeignCurrency,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	// Moving money between own accounts is a journal entry with a form.
	functions.RegisterTyped(registry, "transferFunds", svc.TransferFunds,
		functions.WithPermission("journalentry", plugincaps.ActionCreate))
	functions.RegisterTyped(registry, "voidFundTransfer", svc.VoidFundTransfer,
		functions.WithPermission("journalentry", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fundTransfer", IDKey: "transfer_id", ReasonKey: "reason", ReasonRequired: true}))
	// Between companies of one workspace. What is done in the other company is
	// checked in the service with the caller's own roles there.
	functions.RegisterTyped(registry, "getSisterCompanies", svc.GetSisterCompanies,
		functions.WithPermission("account", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setSisterCompany", svc.SetSisterCompany,
		functions.WithPermission("account", plugincaps.ActionEdit), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "getSisterDocument", svc.GetSisterDocument,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getSisterDocuments", svc.GetSisterDocuments,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "draftSisterBill", svc.DraftSisterBill,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "getSisterPaymentChoices", svc.GetSisterPaymentChoices,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getSisterPayments", svc.GetSisterPayments,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "recordSisterPayment", svc.RecordSisterPayment,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "voidSisterPayment", svc.VoidSisterPayment,
		functions.WithPermission("journalentry", plugincaps.ActionEdit), functions.WithWholeCompany())
	// The electronic form of an invoice. Making one is acting on the invoice,
	// as emailing it is; the service also checks what the caller's roles show.
	functions.RegisterTyped(registry, "getEInvoice", svc.GetEInvoice,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "makeEInvoice", svc.MakeEInvoice,
		functions.WithPermission("invoice", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "invoice", Verb: "make_e_invoice", IDKey: "invoice_id"}))
	functions.RegisterTyped(registry, "getEInvoiceFile", svc.GetEInvoiceFile,
		functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())
	// Bank reconciliation is accounting work: journal entry rights.
	functions.RegisterTyped(registry, "importBankStatement", svc.ImportBankStatement,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany(),
		functions.WithRecord("Account", "account_id"))
	functions.RegisterTyped(registry, "getBankReconciliation", svc.GetBankReconciliation,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "matchBankStatementLine", svc.MatchBankStatementLine,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "matchBankStatementLines", svc.MatchBankStatementLines,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "unmatchBankStatementLine", svc.UnmatchBankStatementLine,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "removeBankStatementLines", svc.RemoveBankStatementLines,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "getBankSignOff", svc.GetBankSignOff,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "completeBankSignOff", svc.CompleteBankSignOff,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany(),
		functions.WithRecord("Account", "account_id"))
	functions.RegisterTyped(registry, "reopenBankSignOff", svc.ReopenBankSignOff,
		functions.WithPermission("journalentry", plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "bankSignOff", IDKey: "sign_off_id", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "getUnsettledCardSales", svc.GetUnsettledCardSales,
		functions.WithPermission("journalentry", plugincaps.ActionView), functions.WithWholeCompany(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "settleCardClearing", svc.SettleCardClearing,
		functions.WithPermission("journalentry", plugincaps.ActionCreate), functions.WithWholeCompany())

	functions.RegisterTyped(registry, "convertCurrency", func(ctx context.Context, req types.ConvertCurrencyRequest) (any, error) {
		converted, rate, err := svc.ConvertCurrency(ctx, req.Amount, req.From, req.To)
		if err != nil {
			return nil, err
		}
		return map[string]any{"amount": req.Amount, "from": req.From, "to": req.To, "rate": rate, "converted": converted}, nil
	}, functions.WithPermission("sale", plugincaps.ActionView), functions.WithReadOnly())
}

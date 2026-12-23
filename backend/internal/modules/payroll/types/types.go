package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityPayrollRun  = "PayrollRun"
	EntityPayslip     = "Payslip"
	EntityPayslipLine = "PayslipLine"
	// EntityPayrollLeaveDay is a day a run took off a salary: unpaid leave, an
	// absence or a late clock-in (and the run that gave it back when it no
	// longer held).
	EntityPayrollLeaveDay = "PayrollLeaveDay"
	// EntityPayrollPaidDay is a day off a run paid an hourly employee (leave
	// or a public holiday), and the run that took it back when the leave was
	// cancelled.
	EntityPayrollPaidDay = "PayrollPaidDay"
	// EntityPayrollLiability is what payroll owes for a liability (tax,
	// deductions, benefits); EntityPayrollRemittance is a payment of it.
	EntityPayrollLiability  = "PayrollLiability"
	EntityPayrollRemittance = "PayrollRemittance"
	EntitySalaryComponent   = "SalaryComponent"
	// EntityPayrollTaxBracket is a company's progressive income-tax band
	// (payroll_tax_brackets; rate is a percent, up_to NULL = no upper limit).
	EntityPayrollTaxBracket = "PayrollTaxBracket"
	// EntityEmployeeSalaryComponent assigns a salary component to one
	// employee, optionally with the employee's own amount or rate.
	EntityEmployeeSalaryComponent = "EmployeeSalaryComponent"
	// EntityPayrollPayItem is pay or a deduction taken once (payroll_pay_items):
	// a bonus, a penalty, back pay, a loan instalment.
	EntityPayrollPayItem = "PayrollPayItem"
)

// PluginSpec returns the payroll entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "payroll",
		Title:            "Payroll",
		Description:      "Payroll runs, payslips and salary components",
		CatalogStatus:    "production",
		EnabledByDefault: false,
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityPayrollRun,
				Table:               "payroll_runs",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				AllowedFilterFields: []string{"run_type"},
				AllowedSortFields:   []string{"period_start", "run_number"},
				ReadOnly:            true,
				AllowedStatuses:     []string{"processing", "calculated", "approved", "partially_paid", "paid", "error", "cancelled"},
				DefaultStatus:       "processing",
				Transitions: []pluginkit.StatusTransition{
					{From: "processing", To: "calculated"},
					{From: "processing", To: "error"},
					{From: "processing", To: "cancelled"},
					{From: "calculated", To: "approved"},
					{From: "calculated", To: "cancelled"},
					{From: "error", To: "cancelled"},
					{From: "approved", To: "partially_paid"},
					{From: "approved", To: "paid"},
					{From: "partially_paid", To: "paid"},
					// A payment that came back.
					{From: "partially_paid", To: "approved"},
					{From: "paid", To: "partially_paid"},
					{From: "paid", To: "approved"},
					{From: "approved", To: "cancelled"},
				},
			},
			{Name: EntityPayslip, Table: "payslips", PolicyFlags: pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable, AllowedFilterFields: []string{"employee_id", "payroll_run_id"}, AllowedSortFields: []string{"period_end"}, ReadOnly: true},
			// A payslip's parts, written with it by the payroll calculation.
			{Name: EntityPayslipLine, Table: "payslip_lines", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"payslip_id"}, AllowedSortFields: []string{"sort_order"}, ReadOnly: true},
			// Written by run approval and remitPayrollLiability.
			{Name: EntityPayrollLiability, Table: "payroll_liabilities", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"liability"}, ReadOnly: true},
			{Name: EntityPayrollRemittance, Table: "payroll_remittances", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"liability"}, AllowedSortFields: []string{"payment_date"}, ReadOnly: true},
			// Payouts of a run, and the ones that came back.
			{Name: EntityPayrollPayment, Table: "payroll_payments", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"payroll_run_id", "kind", "method", "payslip_id"}, AllowedSortFields: []string{"payment_date"}, ReadOnly: true},
			// Unpaid leave days deducted by the payroll calculation.
			{Name: EntityPayrollLeaveDay, Table: "payroll_leave_days", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"employee_id", "payroll_run_id", "refunded_in_run_id", "status", "leave_day", "reason"}, AllowedSortFields: []string{"leave_day"}, ReadOnly: true},
			{Name: EntityPayrollPaidDay, Table: "payroll_paid_days", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"employee_id", "kind", "payroll_run_id", "payslip_id", "leave_request_id", "recovered_in_run_id", "status", "paid_day"}, AllowedSortFields: []string{"paid_day"}, ReadOnly: true},
			{
				Name:                EntitySalaryComponent,
				Table:               "salary_components",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				AllowedFilterFields: []string{"component_type", "calculation_type", "is_taxable", "is_active", "applies_to", "statutory_code"},
				AllowedSortFields:   []string{"name", "component_type", "amount", "rate"},
			},
			{
				Name:                EntityEmployeeSalaryComponent,
				Table:               "employee_salary_components",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				RequiredFields:      []string{"salary_component_id", "employee_id"},
				AllowedFilterFields: []string{"salary_component_id", "employee_id"},
				AllowedSortFields:   []string{"starts_on"},
			},
			{
				Name:                EntityPayrollPayItem,
				Table:               "payroll_pay_items",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				RequiredFields:      []string{"employee_id", "name", "amount", "effective_date"},
				AllowedFilterFields: []string{"employee_id", "status", "kind", "effective_date", "paid_in_run_id", "source_type", "source_id"},
				AllowedSortFields:   []string{"effective_date", "amount", "name"},
				AllowedStatuses:     []string{PayItemDraft, PayItemApproved, PayItemInRun, PayItemCancelled},
				DefaultStatus:       PayItemDraft,
				Transitions: []pluginkit.StatusTransition{
					{From: PayItemDraft, To: PayItemApproved},
					{From: PayItemDraft, To: PayItemCancelled},
					{From: PayItemApproved, To: PayItemInRun},
					{From: PayItemApproved, To: PayItemCancelled},
					{From: PayItemInRun, To: PayItemApproved},
				},
			},
			{
				Name:                EntityEmployeeLoan,
				Table:               "employee_loans",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				RequiredFields:      []string{"employee_id", "principal", "first_deduction_date"},
				AllowedFilterFields: []string{"employee_id", "status", "kind"},
				AllowedSortFields:   []string{"principal", "outstanding", "first_deduction_date", "paid_out_on"},
				AllowedStatuses:     []string{LoanRequested, LoanApproved, LoanActive, LoanSettled, LoanWrittenOff, LoanRejected, LoanCancelled},
				DefaultStatus:       LoanRequested,
				Transitions: []pluginkit.StatusTransition{
					{From: LoanRequested, To: LoanApproved},
					{From: LoanRequested, To: LoanRejected},
					{From: LoanRequested, To: LoanCancelled},
					{From: LoanApproved, To: LoanActive},
					{From: LoanApproved, To: LoanCancelled},
					{From: LoanActive, To: LoanSettled},
					{From: LoanActive, To: LoanWrittenOff},
					{From: LoanActive, To: LoanCancelled},
					// A repayment, write-off or payroll run undone.
					{From: LoanSettled, To: LoanActive},
					{From: LoanWrittenOff, To: LoanActive},
				},
			},
			// What was paid out and came back on a loan, written with its journals.
			{Name: EntityEmployeeLoanEntry, Table: "employee_loan_entries", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"loan_id", "entry_type", "payroll_run_id"}, AllowedSortFields: []string{"entry_date"}, ReadOnly: true},
			// What leavers are owed besides their last salary, written by the
			// final settlement functions.
			{
				Name:                EntityFinalSettlement,
				Table:               "final_settlements",
				PolicyFlags:         pluginkit.FlagStandardIsolation,
				AllowedFilterFields: []string{"employee_id", "status", "last_day", "leaving_as"},
				AllowedSortFields:   []string{"last_day", "total_pay", "prepared_at"},
				AllowedStatuses:     []string{SettlementDraft, SettlementApproved, SettlementCancelled},
				DefaultStatus:       SettlementDraft,
				Transitions: []pluginkit.StatusTransition{
					{From: SettlementDraft, To: SettlementApproved},
					{From: SettlementDraft, To: SettlementCancelled},
					{From: SettlementApproved, To: SettlementCancelled},
				},
				ReadOnly: true,
			},
			{Name: EntityFinalSettlementLine, Table: "final_settlement_lines", PolicyFlags: pluginkit.FlagStandardIsolation, AllowedFilterFields: []string{"settlement_id"}, AllowedSortFields: []string{"sort_order"}, ReadOnly: true},
			{
				Name:                EntityPayrollTaxBracket,
				Table:               "payroll_tax_brackets",
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagSoftDeletable,
				AllowedFilterFields: []string{"is_active"},
				AllowedSortFields:   []string{"up_to", "rate", "sort_order", "name"},
			},
		},
		// Calculating a run (create), approving it (approve) and paying it
		// (edit) are separate duties.
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "payrollrun", Actions: []string{"view", "create", "approve", "edit"}},
		},
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization, plugincaps.CapHRCalendar, plugincaps.CapHRLeaving},
		Uses:     []pluginkit.Capability{plugincaps.CapFinancePost, plugincaps.CapCommissionPayroll},
		// payroll.payslips tells the kernel's notifications who a run paid.
		Provides: []pluginkit.Capability{plugincaps.CapPayrollPayslips},
		// A company provisioned in a country with a locale pack gets the
		// pack's income-tax brackets.
		Subscribes: []string{"company.provisioned"},
		Functions: []string{
			"processPayroll",
			"getMyPayslips",
			"getPayrollYearSummary",
			"getPayrollRegister",
			"submitPayrollRun",
			"approvePayrollRun",
			"cancelPayrollRun",
			"payPayrollRun",
			"markPayslipPaymentFailed",
			"changePayrollBookingDate",
			"remitPayrollLiability",
			"reversePayrollRun",
			"getPayrollBankFile",
			"approvePayrollPayItems",
			"cancelPayrollPayItem",
			"importPayrollPayItems",
			"getPaidHours",
			"correctPaidHours",
			"approveEmployeeLoan",
			"rejectEmployeeLoan",
			"cancelEmployeeLoan",
			"rescheduleEmployeeLoan",
			"payOutEmployeeLoan",
			"recordEmployeeLoanRepayment",
			"writeOffEmployeeLoan",
			"reverseEmployeeLoanEntry",
			"getFinalSettlement",
			"prepareFinalSettlement",
			"approveFinalSettlement",
			"cancelFinalSettlement",
			"getMyLoans",
			"requestMyLoan",
			"withdrawMyLoanRequest",
		},
	}
}

// PayrollRunRequest approves a calculated payroll run.
type PayrollRunRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
}

// PayrollRunResult summarizes an approved payroll run, or one submitted for
// approval: Status is "approved", or "pending" while its approval request
// waits (ApprovalRequestID; ApprovalChain names the chain routing it).
type PayrollRunResult struct {
	Processed         bool   `json:"processed"`
	Status            string `json:"status,omitempty"`
	ApprovalRequestID string `json:"approval_request_id,omitempty"`
	ApprovalChain     string `json:"approval_chain,omitempty"`
	// AlreadyRequested: the run was waiting for its approval request already;
	// nothing new was sent.
	AlreadyRequested bool    `json:"already_requested,omitempty"`
	PayslipCount     int     `json:"payslip_count"`
	TotalNetPay      float64 `json:"total_net_pay"`
	JournalEntryID   string  `json:"journal_entry_id,omitempty"`
}

// CancelPayrollRunRequest cancels a payroll run that was not approved.
type CancelPayrollRunRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
}

// CancelPayrollRunResult reports a cancellation.
type CancelPayrollRunResult struct {
	Cancelled        bool `json:"cancelled"`
	AlreadyCancelled bool `json:"already_cancelled,omitempty"`
}

// ReversePayrollRunRequest undoes the approval of an unpaid run, for the
// reason given, dated ReversalDate (YYYY-MM-DD; blank is today).
type ReversePayrollRunRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
	Reason       string `json:"reason"`
	ReversalDate string `json:"reversal_date,omitempty"`
}

// ReversePayrollRunResult reports a reversal.
type ReversePayrollRunResult struct {
	Reversed       bool   `json:"reversed"`
	PayslipCount   int    `json:"payslip_count"`
	JournalEntryID string `json:"journal_entry_id,omitempty"`
}

// PayrollBankFileRequest asks for an approved run's bank transfers.
type PayrollBankFileRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
	// PaymentID asks for one payment's transfers, made already.
	PaymentID string `json:"payment_id,omitempty"`
}

// PayrollBankTransfer is one employee's net pay to their bank account.
type PayrollBankTransfer struct {
	PayslipID    string  `json:"payslip_id"`
	EmployeeID   string  `json:"employee_id"`
	EmployeeName string  `json:"employee_name"`
	BankName     string  `json:"bank_name"`
	BankAccount  string  `json:"bank_account_number"`
	Amount       float64 `json:"amount"`
	Reference    string  `json:"reference"`
}

// PayrollBankFile is a run's bank transfers and the employees without a
// bank account.
type PayrollBankFile struct {
	RunNumber      string                `json:"run_number"`
	PayDate        string                `json:"pay_date"`
	Currency       string                `json:"currency"`
	Transfers      []PayrollBankTransfer `json:"transfers"`
	WithoutAccount []PayrollBankTransfer `json:"without_account"`
	Total          float64               `json:"total"`
}

// Payroll liabilities (payroll_liabilities.liability).
const (
	LiabilityIncomeTax  = "income_tax"
	LiabilityDeductions = "deductions"
	LiabilityBenefits   = "benefits"
	// LiabilityEmployerContributions are the employer's statutory
	// contributions (social insurance and the like).
	LiabilityEmployerContributions = "employer_contributions"
)

// Liabilities lists the payroll liabilities in display order.
var Liabilities = []string{LiabilityIncomeTax, LiabilityDeductions, LiabilityBenefits, LiabilityEmployerContributions}

// RemitPayrollLiabilityRequest pays over Amount of a liability from a bank
// or cash account; RemittanceID (a UUID the caller chooses) makes a retry
// safe.
type RemitPayrollLiabilityRequest struct {
	RemittanceID     string  `json:"remittance_id"`
	Liability        string  `json:"liability"`
	Amount           float64 `json:"amount"`
	PaymentAccountID string  `json:"payment_account_id"`
	PaymentDate      string  `json:"payment_date"`
	Reference        string  `json:"reference"`
}

// RemitPayrollLiabilityResult is the remittance and what is still owed.
type RemitPayrollLiabilityResult struct {
	RemittanceID    string  `json:"remittance_id"`
	JournalID       string  `json:"journal_id,omitempty"`
	Outstanding     float64 `json:"outstanding"`
	AlreadyRecorded bool    `json:"already_recorded,omitempty"`
}

---
sidebar_position: 1
---

# Payroll Module

Documentation for the `payroll` backend module in **linear-erp** (People & HR suite).

## Overview

The `payroll` module executes end-to-end payroll runs (regular, off-cycle, and final settlements), payslips, recurring salary components, statutory tax brackets, advances/loans, and ledger/payment posting.

### Pay Runs, Proration, Statutory Reporting & Final Settlements

- **Attendance, Timesheets & Proration (`PayrollRun`, `Payslip`, `PayrollPayItem`)**: Pays hourly staff from approved timesheets and paid leave (plus optional public holidays), calculates daily/weekly/holiday overtime once per hour, applies absence/lateness deductions (`payroll_leave_days`), and prorates mid-period salary changes by exact day.
- **Advances, Loans & Commissions**: Tracks approved staff advances/loans (`EmployeeLoan`, receivable account `1150`) deducted in monthly installments, and—when `commission_with_payroll` is active—aggregates approved sales commissions into a single `commission` pay item.
- **Approvals, Payments & Register**: Secondary approval posts accrual journals; runs settle in one or partial payments across cash/bank accounts (`PayrollPayment`) with reversal support. `getPayrollRegister` generates statutory scheme breakdowns (gated by `employeecompensation:view`), and `prepareFinalSettlement` / `approveFinalSettlement` computes unused leave and end-of-service pay for leavers.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `payroll` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/payroll`) |
| **Frontend Module(s)** | Payroll (`/erp/payroll`) |
| **Source Directory** | `backend/internal/modules/payroll` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `PayrollRun` | `payroll_runs` | Read-only | 30 | `processing`, `calculated`, `approved`, `partially_paid`, `paid`, `error`, `cancelled` (default: `processing`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `run_type` | `id`, `name`, `created_at`, `updated_at`, `period_start`, `run_number` |
| `Payslip` | `payslips` | Read-only | 36 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `payroll_run_id` | `id`, `name`, `created_at`, `updated_at`, `period_end` |
| `PayslipLine` | `payslip_lines` | Read-only | 11 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `payslip_id` | `id`, `name`, `created_at`, `updated_at`, `sort_order` |
| `PayrollLiability` | `payroll_liabilities` | Read-only | 7 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `liability` | `id`, `name`, `created_at`, `updated_at` |
| `PayrollRemittance` | `payroll_remittances` | Read-only | 12 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `liability` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `PayrollPayment` | `payroll_payments` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `payroll_run_id`, `kind`, `method`, `payslip_id` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `PayrollLeaveDay` | `payroll_leave_days` | Read-only | 15 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `payroll_run_id`, `refunded_in_run_id`, `leave_day`, `reason` | `id`, `name`, `created_at`, `updated_at`, `leave_day` |
| `PayrollPaidDay` | `payroll_paid_days` | Read-only | 15 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind`, `payroll_run_id`, `payslip_id`, `leave_request_id`, `recovered_in_run_id`, `paid_day` | `id`, `name`, `created_at`, `updated_at`, `paid_day` |
| `SalaryComponent` | `salary_components` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `component_type`, `calculation_type`, `is_taxable`, `is_active`, `applies_to`, `statutory_code` | `id`, `name`, `created_at`, `updated_at`, `component_type`, `amount`, `rate` |
| `EmployeeSalaryComponent` | `employee_salary_components` | Read / Write | 17 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `salary_component_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `starts_on` |
| `PayrollPayItem` | `payroll_pay_items` | Read / Write | 28 | `draft`, `approved`, `in_run`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind`, `effective_date`, `paid_in_run_id`, `source_type`, `source_id` | `id`, `name`, `created_at`, `updated_at`, `effective_date`, `amount` |
| `EmployeeLoan` | `employee_loans` | Read / Write | 25 | `requested`, `approved`, `active`, `settled`, `written_off`, `rejected`, `cancelled` (default: `requested`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind` | `id`, `name`, `created_at`, `updated_at`, `principal`, `outstanding`, `first_deduction_date`, `paid_out_on` |
| `EmployeeLoanEntry` | `employee_loan_entries` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `loan_id`, `entry_type`, `payroll_run_id` | `id`, `name`, `created_at`, `updated_at`, `entry_date` |
| `FinalSettlement` | `final_settlements` | Read-only | 25 | `draft`, `approved`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `last_day`, `leaving_as` | `id`, `name`, `created_at`, `updated_at`, `last_day`, `total_pay`, `prepared_at` |
| `FinalSettlementLine` | `final_settlement_lines` | Read-only | 14 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `settlement_id` | `id`, `name`, `created_at`, `updated_at`, `sort_order` |
| `PayrollTaxBracket` | `payroll_tax_brackets` | Read / Write | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `up_to`, `rate`, `sort_order` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `processPayroll` | Mutating | `company_id`, `employee_ids`, `pay_date`, `period_end`, `period_start`, `run_number`, `run_type`, `tenant_id` |
| `getMyPayslips` | Read-only | `year` |
| `getPayrollYearSummary` | Read-only | `year` |
| `getPayrollRegister` | Read-only | `payroll_run_id`, `period_from`, `period_to` |
| `submitPayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `approvePayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `cancelPayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `payPayrollRun` | Mutating | `company_id`, `payment_account_id`, `payment_date`, `payment_id`, `payment_method`, `payroll_run_id`, `payslip_ids`, `reference`, `tenant_id` |
| `markPayslipPaymentFailed` | Mutating | `payslip_id`, `reason`, `return_date`, `return_id` |
| `changePayrollBookingDate` | Mutating | `accrual_date`, `company_id`, `payroll_run_id`, `tenant_id` |
| `remitPayrollLiability` | Mutating | `amount`, `liability`, `payment_account_id`, `payment_date`, `reference`, `remittance_id` |
| `reversePayrollRun` | Mutating | `company_id`, `payroll_run_id`, `reason`, `reversal_date`, `tenant_id` |
| `getPayrollBankFile` | Read-only | `company_id`, `payment_id`, `payroll_run_id`, `tenant_id` |
| `approvePayrollPayItems` | Mutating | `id`, `ids` |
| `cancelPayrollPayItem` | Mutating | `id`, `reason` |
| `importPayrollPayItems` | Mutating | `import_id`, `rows` |
| `getPaidHours` | Read-only | `timesheet_id`, `work_date` |
| `correctPaidHours` | Mutating | `hours`, `reason`, `timesheet_id`, `work_date` |
| `approveEmployeeLoan` | Mutating | `id`, `reason` |
| `rejectEmployeeLoan` | Mutating | `id`, `reason` |
| `cancelEmployeeLoan` | Mutating | `id`, `reason` |
| `rescheduleEmployeeLoan` | Mutating | `id`, `installment_amount`, `next_deduction_date` |
| `payOutEmployeeLoan` | Mutating | `id`, `payment_account_id`, `payment_date`, `payment_method`, `reference` |
| `recordEmployeeLoanRepayment` | Mutating | `amount`, `id`, `payment_account_id`, `payment_date`, `payment_method`, `reference`, `repayment_id` |
| `writeOffEmployeeLoan` | Mutating | `id`, `reason` |
| `reverseEmployeeLoanEntry` | Mutating | `entry_id`, `reason` |
| `getFinalSettlement` | Read-only | `employee_id`, `id`, `reason` |
| `prepareFinalSettlement` | Mutating | `employee_id`, `lines`, `notes` |
| `approveFinalSettlement` | Mutating | `employee_id`, `id`, `reason` |
| `cancelFinalSettlement` | Mutating | `employee_id`, `id`, `reason` |
| `getMyLoans` | Read-only | — |
| `requestMyLoan` | Mutating | `first_deduction_date`, `installment_amount`, `kind`, `principal`, `reason`, `request_id` |
| `withdrawMyLoanRequest` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/payroll/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `payrollrun` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapPayrollPayslips`
- **Requires**: `CapAuthorization`, `CapHRCalendar`, `CapHRLeaving`
- **Uses (Optional)**: `CapCommissionPayroll`, `CapFinancePost`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `company.provisioned`
- **Owned Tables (`erp.*`)**: `employee_loan_entries`, `employee_loans`, `employee_salary_components`, `final_settlement_lines`, `final_settlements`, `payroll_leave_days`, `payroll_liabilities`, `payroll_paid_days`, `payroll_pay_items`, `payroll_payments`, `payroll_remittances`, `payroll_runs`, `payroll_tax_brackets`, `payslip_lines`, `payslips`, `salary_components`
- **Personal Data (`PersonalData`) Tables**: `employee_loans`, `employee_salary_components`, `final_settlement_lines`, `final_settlements`, `payroll_pay_items`, `payslips`

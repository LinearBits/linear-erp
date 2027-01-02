---
sidebar_position: 1
---

# HR Module

Documentation for the `hr` backend module in **linear-erp** (People & HR suite).

## Overview

The `hr` module owns employee master records, departments, leave requests and balances, public holidays, browser and POS attendance clocking, employee documents, employment contracts, and scheduled pay/job changes.

### Employees, Leave, Attendance & Lifecycle Guards

- **Employees, Pay/Job History & Leavers (`Employee`, `employee_changes`)**: Schedules future pay and job changes (`changeEmployeePay`, `changeEmployeeJob`) with effective dates. Guards prevent non-sole-owner users from altering their own pay (`identity.GuardOwnPay`), and `closeEmployeeAccess` / termination status automatically synchronizes linked login access (`CapUserWrite`).
- **Leave & Holidays (`LeaveRequest`, `LeaveBalance`, `LeaveType`, `CompanyHoliday`)**: Evaluates `hr.leave.policy` on both submission and approval, enforces overlap/balance/no-self-approval rules, skips public holidays, and supports audited manual adjustments (`adjustLeaveBalance`).
- **Attendance & Reminders**: Tracks clock-ins/outs from the web or paired POS terminals (`clock_in_source`), feeds draft timesheets, flags attendance/timesheet mismatches (`getAttendanceNotOnTimesheet`), and sends 60/30/7/0-day expiration reminders for contracts and verified `EmployeeDocument` scans.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `hr` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | HR (`/erp/hr`) |
| **Source Directory** | `backend/internal/modules/hr` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `employee` | `employees` | Read / Write | 71 | default: `active` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email`, `department_id`, `user_id`, `employment_status`, `manager_id`, `termination_date` | `id`, `name`, `created_at`, `updated_at`, `full_name`, `termination_date` |
| `department` | `departments` | Read / Write | 23 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `leaverequest` | `leave_requests` | Read-only | 27 | `pending`, `approved`, `rejected`, `cancelled` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `start_date`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `start_date`, `end_date` |
| `attendance` | `attendance` | Read / Write | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `work_date`, `clock_in_source`, `clock_out_source` | `id`, `name`, `created_at`, `updated_at`, `work_date` |
| `leavebalance` | `leave_balances` | Read-only | 11 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `year`, `employee_id`, `leave_type_id` | `id`, `name`, `created_at`, `updated_at`, `year` |
| `leavebalanceadjustment` | `leave_balance_adjustments` | Read-only | 12 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `leave_balance_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at` |
| `companyholiday` | `company_holidays` | Read / Write | 14 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `holiday_date`, `repeats_yearly` | `id`, `name`, `created_at`, `updated_at`, `holiday_date` |
| `timelog` | `time_logs` | Read / Write | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `task_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `log_date` |
| `leavetype` | `leave_types` | Read / Write | 23 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `is_paid` | `id`, `name`, `created_at`, `updated_at`, `days_per_year` |
| `EmployeeDocument` | `employee_documents` | Read / Write | 20 | `pending`, `verified`, `rejected` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `doc_type`, `expires_on` | `id`, `name`, `created_at`, `updated_at`, `expires_on`, `issued_on` |
| `EmploymentContract` | `employment_contracts` | Read / Write | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `contract_type`, `ends_on` | `id`, `name`, `created_at`, `updated_at`, `starts_on`, `ends_on` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `verifyEmployeeDocument` | Mutating | `id`, `reason`, `version` |
| `rejectEmployeeDocument` | Mutating | `id`, `reason`, `version` |
| `getStaffDatesComingUp` | Read-only | `employee_id`, `within_days` |
| `createLeaveRequest` | Mutating | `employee_id`, `end_date`, `leave_type_id`, `reason`, `start_date` |
| `approveLeaveRequest` | Mutating | `id` |
| `rejectLeaveRequest` | Mutating | `id`, `reason` |
| `cancelLeaveRequest` | Mutating | `id` |
| `previewLeaveRequest` | Read-only | `employee_id`, `end_date`, `leave_type_id`, `reason`, `start_date` |
| `getLeaveReviewDetails` | Read-only | `ids` |
| `getMyLeave` | Read-only | `year` |
| `adjustLeaveBalance` | Mutating | `days`, `employee_id`, `leave_type_id`, `reason`, `year` |
| `clockAttendance` | Mutating | `action` |
| `getMyAttendance` | Read-only | — |
| `getAttendanceNotOnTimesheet` | Read-only | `from`, `to` |
| `getMyEmployeeProfile` | Read-only | — |
| `updateMyEmployeeProfile` | Mutating | `emergency_contact_name`, `emergency_contact_phone`, `phone`, `photo_url` |
| `changeEmployeePay` | Mutating | `effective_from`, `employee_id`, `hourly_rate`, `reason`, `salary`, `salary_type` |
| `changeEmployeeJob` | Mutating | `department_id`, `effective_from`, `employee_id`, `employment_type`, `job_title`, `manager_id`, `reason` |
| `cancelEmployeeChange` | Mutating | `employee_id`, `id` |
| `getEmployeeChanges` | Read-only | `employee_id` |
| `closeEmployeeAccess` | Mutating | `employee_id` |
| `getHRSettings` | Read-only | — |
| `updateHRSettings` | Mutating | `absence_deduction_from`, `commission_pay_name`, `commission_taxable`, `commission_with_payroll`, `employee_number_auto`, `employee_number_digits`, `employee_number_prefix`, `end_of_service_max_months`, `end_of_service_min_years`, `end_of_service_resigned_tiers`, `end_of_service_taxable`, `end_of_service_tiers` (+26 more) |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/hr/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `employee` (view, create, edit, delete, configure); `employeedocument` (view, create, edit, delete, approve); `employmentcontract` (view, create, edit, delete); `employeecompensation` (view, edit); `leaverequest` (view, approve)
- **Workflow Business Rules (`logic/catalog`)**:
  - `hr.leave.policy` (**Leave request policy**) — Whether leave may be taken: the notice a leave type needs, the balance it may draw on, a cap on consecutive days, and whether approved days deduct pay. Asked when a request is sent; your own version is asked again when it is approved, with the balance of that day.

## Capabilities, Events & Tables

- **Provides**: `CapHRAccounts`, `CapHRAttendance`, `CapHRCalendar`, `CapHRLeaving`, `CapHRLookup`, `CapHRTillClock`, `CapHRTillStaff`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapUserWrite`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `company.provisioned`
- **Owned Tables (`erp.*`)**: `attendance`, `company_holidays`, `departments`, `employee_certifications`, `employee_changes`, `employee_documents`, `employees`, `employment_contracts`, `leave_balance_adjustments`, `leave_balances`, `leave_requests`, `leave_types`, `staff_date_reminders`, `time_logs`
- **Personal Data (`PersonalData`) Tables**: `attendance`, `employee_certifications`, `employee_changes`, `employee_documents`, `employees`, `employment_contracts`, `leave_balance_adjustments`, `leave_balances`, `leave_requests`

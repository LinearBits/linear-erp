---
sidebar_position: 1
---

# Time Tracking Module

Documentation for the `timesheets` backend module in **linear-erp** (People & HR suite).

## Overview

The `timesheets` module tracks employee projects, billable/non-billable time entries, weekly timesheet submissions, overtime rules, and payroll integration.

### Weekly Tracking, Reopening & Overtime

- **Projects, Timesheets & Entries (`Project`, `Timesheet`, `TimesheetEntry`)**: Aggregates daily logged hours (`logTimeEntry`) and attendance shifts into weekly timesheets (`submitTimesheet`, `approveTimesheet`, `rejectTimesheet`).
- **Reopening & Payroll Lock**: Approved timesheets can be reopened with an audit reason (`reopenTimesheet`) only as long as payroll has not already paid hours from them. Submitting a timesheet evaluates `timesheets.overtime_policy`, and HR settings decide whether approved hours and rates feed payroll runs.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `timesheets` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/timesheets`) |
| **Frontend Module(s)** | Timesheets (`/erp/timesheets`) |
| **Source Directory** | `backend/internal/modules/timesheets` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Project` | `projects` | Read / Write | 22 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date` |
| `Timesheet` | `timesheets` | Read / Write | 26 | `draft`, `submitted`, `approved`, `rejected`, `archived` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id` | `id`, `name`, `created_at`, `updated_at` |
| `TimesheetEntry` | `timesheet_entries` | Read / Write | 27 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `timesheet_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `work_date` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getPendingTimesheetApprovalIds` | Read-only | — |
| `submitTimesheet` | Mutating | `id` |
| `approveTimesheet` | Mutating | `id` |
| `rejectTimesheet` | Mutating | `id`, `reason` |
| `reopenTimesheet` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/timesheets/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `timesheet` (view, create, edit, delete); `project` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `timesheets.overtime_policy` (**Timesheet overtime policy**) — Where overtime starts, what it pays, and which hours need approval. Payroll pays what your own version decides when HR settings let the overtime policy rule decide. The built-in version is an example: it changes neither pay nor approval.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: `CapAuthorization`, `CapHRAttendance`, `CapHRCalendar`, `CapUserLookup`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `projects`, `time_logs`, `timesheet_entries`, `timesheets`
- **Personal Data (`PersonalData`) Tables**: `time_logs`, `timesheet_entries`, `timesheets`

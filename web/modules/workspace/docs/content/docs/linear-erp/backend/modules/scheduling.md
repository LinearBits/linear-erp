---
sidebar_position: 1
---

# Employee Scheduling Module

Documentation for the `scheduling` backend module in **linear-erp** (People & HR suite).

## Overview

The `scheduling` module builds, validates, publishes, and cancels employee shift rosters across date ranges and locations.

### Shift Rosters & Labor Guardrails

- **Schedules & Shifts (`Schedule`, `Shift`)**: Drafts weekly or custom shift plans (`draft -> published -> cancelled`) assigned to employees and departments (`publishSchedule`, `cancelSchedule`, `getMySchedule`).
- **Labor Policy Enforcement (`scheduling.roster_policy`)**: Evaluates shift durations, rest gaps, and weekly hour limits on save and publish, rejecting shifts or schedules that violate company labor policies.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `scheduling` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/scheduling`) |
| **Frontend Module(s)** | Staff scheduling (`/erp/scheduling`) |
| **Source Directory** | `backend/internal/modules/scheduling` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Schedule` | `schedules` | Read / Write | 25 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date`, `end_date` |
| `Shift` | `shifts` | Read / Write | 26 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `schedule_id`, `employee_id`, `shift_start`, `shift_end` | `id`, `name`, `created_at`, `updated_at`, `shift_start` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `publishSchedule` | Mutating | `id` |
| `cancelSchedule` | Mutating | `id` |
| `cancelShift` | Mutating | `id` |
| `getMyShifts` | Read-only | `from`, `to` |
| `checkSchedule` | Read-only | `id`, `rules` |
| `findShiftCover` | Read-only | `limit`, `role`, `rules`, `schedule_id`, `shift_end`, `shift_id`, `shift_start` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/scheduling/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules (`logic/catalog`)**:
  - `scheduling.roster_policy` (**Roster labor policy**) — The rest, hours and days in a row that one kind of employee is rostered for. A limit your own rule gives binds: a shift past it is not saved and its schedule not published. The built-in limits are only reported by the roster check.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `schedules`, `shifts`
- **Personal Data (`PersonalData`) Tables**: `shifts`

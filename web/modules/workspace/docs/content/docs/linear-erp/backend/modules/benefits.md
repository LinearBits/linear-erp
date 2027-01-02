---
sidebar_position: 1
---

# Employee Benefits Module

Documentation for the `benefits` backend module in **linear-erp** (People & HR suite).

## Overview

The `benefits` module tracks company employee benefit plans and individual employee enrollments with currency-aware monthly cost tracking.

### Plans & Enrollments

- **Benefit Plans (`BenefitPlan`)**: Defines plan codes, providers, coverage tiers, and monthly employer/employee contributions rounded to the company currency's minor-unit precision (`roundMoney`). Plans move `draft -> active -> retired` (and refuse retirement/archiving while active enrollments remain).
- **Employee Enrollments (`BenefitEnrollment`)**: Links active (non-terminated/non-resigned) employees to benefit plans with effective start dates. `terminateBenefitEnrollment` closes an active enrollment on a specified `end_date` (never before its start date) with an optional reason, emitting `entity.status_changed` for downstream payroll/workflow automation.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `benefits` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/benefits`) |
| **Frontend Module(s)** | Benefits (`/erp/benefits`) |
| **Source Directory** | `backend/internal/modules/benefits` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `BenefitPlan` | `benefit_plans` | Read / Write | 23 | `draft`, `active`, `retired` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `plan_code`, `plan_type` | `id`, `name`, `created_at`, `updated_at` |
| `BenefitEnrollment` | `benefit_enrollments` | Read / Write | 25 | `active`, `terminated` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `benefit_plan_id` | `id`, `name`, `created_at`, `updated_at`, `enrollment_date`, `end_date` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `terminateBenefitEnrollment` | Mutating | `end_date`, `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/benefits/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `benefitenrollment` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `benefit_enrollments`, `benefit_plans`
- **Personal Data (`PersonalData`) Tables**: `benefit_enrollments`

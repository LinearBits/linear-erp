---
sidebar_position: 1
---

# Performance Reviews Module

Documentation for the `performance` backend module in **linear-erp** (People & HR suite).

## Overview

The `performance` module manages employee performance goals and structured review cycles with manager/employee sign-off workflows.

### Goals & Review Lifecycle

- **Goals (`PerformanceGoal`)**: Tracks individual objectives, weights, targets, and progress metrics per employee and review period.
- **Performance Reviews (`PerformanceReview`)**: Rates employees on a 1–5 scale across an audited approval lifecycle (`submitPerformanceReview`, `approvePerformanceReview`, `rejectPerformanceReview`, `acknowledgePerformanceReview`), plus employee self-service visibility (`getMyReviews`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `performance` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/performance`) |
| **Frontend Module(s)** | Performance (`/erp/performance`) |
| **Source Directory** | `backend/internal/modules/performance` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `PerformanceReview` | `performance_reviews` | Read / Write | 28 | `draft`, `submitted`, `approved`, `acknowledged` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `reviewer_id` | `id`, `name`, `created_at`, `updated_at`, `review_period_start`, `review_period_end`, `review_date` |
| `PerformanceGoal` | `performance_goals` | Read / Write | 21 | `draft`, `active`, `completed`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `due_date` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `submitPerformanceReview` | Mutating | `id` |
| `approvePerformanceReview` | Mutating | `id` |
| `rejectPerformanceReview` | Mutating | `id`, `reason` |
| `acknowledgePerformanceReview` | Mutating | `id` |
| `getMyReviews` | Read-only | — |
| `getPerformanceReviewActor` | Read-only | — |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/performance/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `performancereview` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `performance_goals`, `performance_reviews`
- **Personal Data (`PersonalData`) Tables**: `performance_goals`, `performance_reviews`

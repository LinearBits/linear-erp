---
sidebar_position: 1
---

# LMS & Training Module

Documentation for the `training` backend module in **linear-erp** (People & HR suite).

## Overview

The `training` module manages internal employee training courses, course enrollments, completions, expirations, and direct imports from the LinearBits Learn curriculum catalog.

### Course Catalog, Self-Service & LinearBits Learn Bridge

- **Courses & Enrollments (`TrainingCourse`, `TrainingEnrollment`)**: Tracks assigned or voluntary employee enrollments (`startTrainingEnrollment`, `startMyTrainingEnrollment`, `completeTrainingEnrollment`, `cancelTrainingEnrollment`) with due dates, completion records, and certificate expiry alerts (`getMyTraining`).
- **Learn Course Bridge**: Authorized workspaces can import courses from LinearBits Learn's catalog (`POST /api/erp/training/learn-courses`, stored with `course_code = "LEARN:<courseId>"`) so employees launch interactive Learn lessons directly from `/erp/training`.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `training` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/training`) |
| **Frontend Module(s)** | Training (`/erp/training`) |
| **Source Directory** | `backend/internal/modules/training` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `TrainingCourse` | `training_courses` | Read / Write | 22 | `draft`, `active`, `retired` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `course_code`, `course_type` | `id`, `name`, `created_at`, `updated_at`, `course_code` |
| `TrainingEnrollment` | `training_enrollments` | Read / Write | 25 | `assigned`, `in_progress`, `completed`, `cancelled` (default: `assigned`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `course_id` | `id`, `name`, `created_at`, `updated_at`, `enrolled_at`, `due_date`, `completed_at`, `expires_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `startTrainingEnrollment` | Mutating | `id` |
| `completeTrainingEnrollment` | Mutating | `completed_at`, `id`, `score` |
| `cancelTrainingEnrollment` | Mutating | `id` |
| `getMyTraining` | Read-only | `offset` |
| `startMyTrainingEnrollment` | Mutating | `id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/training/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `trainingenrollment` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `training_courses`, `training_enrollments`
- **Personal Data (`PersonalData`) Tables**: `training_enrollments`

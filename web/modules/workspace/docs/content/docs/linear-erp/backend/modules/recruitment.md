---
sidebar_position: 1
---

# Applicant Tracking Module

Documentation for the `recruitment` backend module in **linear-erp** (People & HR suite).

## Overview

The `recruitment` module tracks job openings, applicant pipelines, hiring conversions into HR employees, and live collaborative Interview Canvas sessions.

### Pipeline, Hiring & Live Interview Canvas

- **Postings & Applications (`JobPosting`, `JobApplication`)**: Manages open positions, applicant stages, and hiring (`hireApplicant`) which converts a candidate into an HR employee record. Also mirrors synchronized postings/applications from the Linear Jobs suite (`erp_bridge.go`).
- **Interview Canvas (`recruitment/interviewcanvas`)**: Hosts real-time collaborative interview whiteboards (`interview_canvas_sessions`) with authenticated WebSocket tickets (`POST .../ws-ticket`), guest share tokens (`/api/v1/public/interview-canvas/{token}`), and session reopen/end/token-rotation controls.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `recruitment` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/recruitment`) |
| **Frontend Module(s)** | Recruitment (`/erp/recruitment`) |
| **Source Directory** | `backend/internal/modules/recruitment` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `JobPosting` | `job_postings` | Read / Write | 27 | `draft`, `active`, `inactive` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `JobApplication` | `job_applications` | Read / Write | 26 | `applied`, `screening`, `interview`, `offer`, `hired`, `rejected` (default: `applied`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `hireApplicant` | Mutating | `hire_date`, `id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/recruitment/interview-canvas/sessions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}` | Authenticated (`workspace / platform`) |
| `PATCH` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/end` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/reopen` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/rotate-token` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/ws-ticket` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/plugins/recruitment/status` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/public/interview-canvas/{token}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/interview-canvas/{token}/ws` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `jobapplication` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `interview_canvas_sessions`, `job_applications`, `job_postings`
- **Personal Data (`PersonalData`) Tables**: `interview_canvas_sessions`, `job_applications`

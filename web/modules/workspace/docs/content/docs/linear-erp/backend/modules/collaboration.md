---
sidebar_position: 1
---

# Collaboration Module

Documentation for the `collaboration` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `collaboration` module delivers workspace tasks, reusable task templates, and threaded record comments across any ERP entity.

### Tasks, Mentions & Record Threads

- **Tasks & Templates (`Task`, `TaskTemplate`)**: Tracks work items (`todo -> in_progress -> review -> completed`) with due dates, parent subtasks, assignees (`listAssignableMembers`), and links (`linked_entity_type`, `linked_entity_id`) to any business record. Note that helpdesk tickets share the underlying row structure under `tickets` status semantics.
- **Record Comments (`Comment`)**: Attaches discussion threads with `@mentions` (`listMentionableMembers`) and pinned highlights directly onto invoices, orders, customers, projects, and tasks. Authors can edit/delete their own comments and editors can pin items, while generic writes cannot alter another author's wording.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `collaboration` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Collaboration (`/erp/collaboration`) |
| **Source Directory** | `backend/internal/modules/collaboration` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `task` | `tasks` | Read / Write | 48 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `linked_entity_type`, `linked_entity_id`, `parent_task_id`, `assigned_to` | `id`, `name`, `created_at`, `updated_at`, `due_at` |
| `tasktemplate` | `task_templates` | Read / Write | 29 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `comment` | `comments` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `listMentionableMembers` | Read-only | `ids`, `limit`, `q` |
| `listAssignableMembers` | Read-only | `ids`, `limit`, `q` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/collaboration/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `task` (view, create, edit, delete, assign); `comment` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `comments`, `task_templates`, `tasks`
- **Personal Data (`PersonalData`) Tables**: `comments`, `tasks`

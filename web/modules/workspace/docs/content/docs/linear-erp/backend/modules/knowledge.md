---
sidebar_position: 1
---

# Knowledge Base Module

Documentation for the `knowledge` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `knowledge` module powers the workspace internal Knowledge Base: versioned articles, review/approval workflows, personal bookmarks, and customer-linked documentation.

### Articles, Versioning & Locking

- **Articles (`Document`)**: Supports rich Markdown knowledge articles created in draft (`is_public` flag controls customer/staff visibility) and published through review workflows. Generic saves cannot bypass review or force approval status.
- **Immutable Version History (`DocumentVersion`)**: Every saved edit appends a version snapshot and respects cooperative document edit locks (`documentLocking` in `system`) to prevent concurrent overwrites.
- **Bookmarks & Retention**: `KbBookmark` tracks reading-list shortcuts (`kb_bookmarks`), while a scheduled retention hook purges soft-deleted tombstones (`document_tombstones`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `knowledge` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Knowledge (`/erp/knowledge`) |
| **Source Directory** | `backend/internal/modules/knowledge` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `document` | `documents` | Read / Write | 59 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id`, `employee_id`, `is_public`, `approval_status` | `id`, `name`, `created_at`, `updated_at` |
| `kbbookmark` | `kb_bookmarks` | Read / Write | 7 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `document_id`, `list_id` | `id`, `name`, `created_at`, `updated_at` |
| `documentversion` | `document_versions` | Read / Write | 28 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `document_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/knowledge/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `kbbookmark` (create, read, update, delete, list); `document` (edit)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `document_tombstones`, `document_versions`, `documents`, `kb_bookmarks`
- **Personal Data (`PersonalData`) Tables**: `document_versions`, `documents`

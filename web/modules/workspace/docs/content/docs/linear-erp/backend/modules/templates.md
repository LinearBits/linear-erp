---
sidebar_position: 1
---

# Document Templates Module

Documentation for the `templates` backend module in **linear-erp** (Automation & AI suite).

## Overview

The `templates` module powers configurable Handlebars document templates (invoices, receipts, purchase orders, quotes), shared header/footer partials, saved form templates, and server-side PDF/HTML rendering.

### Document Rendering & Form Presets

- **Templates & Partials (`Template`, `TemplatePartial`)**: Validates Handlebars syntax (`POST /api/v1/templates/validate`), previews rendered layouts (`POST /api/v1/templates/preview`), serves standard fallback layouts (`GET /api/v1/templates/standard`), and renders printable PDFs using embedded Noto Sans and Noto Naskh Arabic fonts.
- **Saved Record Templates (`saved_templates`)**: Persists personal or company-wide starter presets (`GET/POST /api/v1/templates/saved`, `POST /api/v1/templates/saved/import`) used by entity creation forms across the ERP.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `templates` |
| **Suite** | Automation & AI (`automation`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/templates` |
| **Frontend Module(s)** | Templates (`/erp/templates`) |
| **Source Directory** | `backend/internal/modules/templates` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `template` | `templates` | Read / Write | 23 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |
| `templatepartial` | `template_partials` | Read-only | 8 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/templates/partials` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/partials` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/preview` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/render` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/templates/saved` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/saved` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/saved/import` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/templates/saved/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/templates/standard` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/templates/validate` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `template` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `saved_templates`, `template_partials`, `templates`
- **Personal Data (`PersonalData`) Tables**: `saved_templates`

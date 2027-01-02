---
sidebar_position: 1
---

# Attachments Module

Documentation for the `attachments` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `attachments` module stores private file uploads attached to any business record across every suite (invoices, expenses, employees, assets, tickets, and contracts).

### Access & Retention

- **Record-Gated Access**: Files live under private object storage (`ATTACHMENT_MAX_MB`, default `20` MB) with no public URL. `GET /api/v1/attachments/{id}/file` streams bytes only after verifying the caller can view the owning record.
- **Issued Document Preservation**: Sales invoices emailed to customers archive their rendered PDF copy via `KeepIssuedDocument`.
- **Staff Document Guard & Customer Merge**: Adding or removing an employee document invalidates prior HR verification states, and customer attachments move automatically when two customer cards are merged (`CustomerRecords`). Soft-deleted attachment records are purged on schedule (`Purge`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `attachments` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/attachments` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/attachments` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `listAttachments` | Read-only | `entity_id`, `entity_type` |
| `removeAttachment` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/attachments/{entityType}/{entityId}/files` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/attachments/{id}/file` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapAttachments`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `record_attachments`
- **Personal Data (`PersonalData`) Tables**: `record_attachments`

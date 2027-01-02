---
sidebar_position: 1
---

# Platform Admin Module

Documentation for the `platformadmin` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `platformadmin` module provides cross-tenant operator functions for platform health, background jobs, tenant lifecycle, and system administration under `/admin/erp`.

### Cross-Tenant Operations

- **Tenant & User Oversight**: Summarizes tenant counts, statuses, access rows, and system-wide audit logs (`getPlatformTenants`, `toggleTenantActive`, `getPlatformUsers`).
- **Deletion, Restore & Erasure Holds**: Inspects deleted workspaces pending purge, restores workspaces within grace periods, or places legal/dispute erasure holds (`placeTenantErasureHold`, `releaseTenantErasureHold`).
- **Job & Health Monitoring**: Exposes `getPlatformJobs` and `triggerPlatformJob` plus subsystem readiness probes used by the operator Health tab.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `platformadmin` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `exception` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/platformadmin` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getSystemHealth` | Read-only | — |
| `getPlatformMetricsSummary` | Read-only | — |
| `getPlatformTenants` | Read-only | — |
| `getPlatformAuditLogs` | Read-only | `actions`, `before`, `before_id`, `limit`, `since` |
| `getPlatformAccessRows` | Read-only | `entity`, `limit` |
| `platformDeleteTenant` | Mutating | `confirmation_name`, `tenant_id` |
| `platformSetTenantActive` | Mutating | `active`, `tenant_id` |
| `platformRunJob` | Mutating | `job` |
| `getPlatformDeletedWorkspaces` | Read-only | — |
| `getPlatformDeletedWorkspaceContents` | Read-only | `tenant_id` |
| `platformRestoreTenant` | Mutating | `tenant_id` |
| `platformHoldWorkspaceErasure` | Mutating | `hold`, `reason`, `tenant_id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/platformadmin/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `platform_admin` (view, admin)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: `CapHRAccounts`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `platform_announcements`, `platform_demo_requests`, `platform_feature_flag_bundles`
- **Personal Data (`PersonalData`) Tables**: None declared

---
sidebar_position: 1
---

# Observability Module

Documentation for the `observability` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `observability` module exposes database performance diagnostics, index suggestions, table bloat metrics, and schema health inspection endpoints for operators.

### Operator Diagnostics (`/api/v1/observability/*`)

- **Query Performance & Indexes**: Reads `pg_stat_statements` top slow queries (`GET /observability/query-performance`) and missing-index heuristics (`GET /observability/index-suggestions`).
- **Storage, Connections & Locks**: Reports table/index sizes, dead tuples/bloat, active connections/locks, cache hit ratios, and schema-health checks behind `observability:view`.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `observability` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/observability` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/observability` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/observability/index-suggestions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/observability/query-insights` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/observability/query-performance` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `system` (read)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: None
- **Personal Data (`PersonalData`) Tables**: None declared

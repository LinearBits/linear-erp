---
sidebar_position: 1
---

# API Keys Module

Documentation for the `apikeys` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `apikeys` module issues, rotates, lists, and revokes scoped API keys for programmatic access to a company's `/api/v1/*` endpoints.

### Security & Scoping Design

- **Write-Once Hashing**: Raw key secrets are generated in the service layer and hashed with `HashKey` before reaching persistence; the database only stores key prefixes, hashes, expiration dates, and metadata.
- **Bounded Least Privilege**: A key is bound to one company and granted specific scope families (`SetScopes`, inspectable via `GET /api/v1/companies/{companyId}/api-keys/scopes`), never exceeding the permissions of the user who created it.
- **Key Rotation & Rate Budgets**: `POST .../roll` atomically issues a replacement key hash (`Roll`) and invalidates the old secret while optional per-key rate limits (`API_KEY_RATE_LIMIT_PER_MIN` ceiling) guard throughput. Every key creation, rotation, and revocation emits an `ApiKey` audit entry.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `apikeys` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/companies/{companyId}/api-keys` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/apikeys` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/companies/{companyId}/api-keys` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/companies/{companyId}/api-keys` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/companies/{companyId}/api-keys/scopes` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/companies/{companyId}/api-keys/{keyId}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/companies/{companyId}/api-keys/{keyId}/roll` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `apikey` (view, create, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `company_api_keys`
- **Personal Data (`PersonalData`) Tables**: None declared

---
sidebar_position: 1
---

# Invitations Module

Documentation for the `invitations` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `invitations` module manages workspace team invitations: issuing role-bounded invites, renewing expired links, revoking invites, and public token verification/acceptance.

### Security & Role-Escalation Checks

- **Bounded Invitations**: An administrator can only invite users into roles they themselves are authorized to grant (`InviterMayStillGrant`); reissuing/resending (`POST .../resend`) generates a fresh hashed token (`TokenHash`) and immediately invalidates earlier tokens.
- **Email-Locked Acceptance**: `validateInvitationToken` and `acceptInvitation` verify that the accepting LinearBits account carries a verified email matching the invited address before granting company role assignments and emitting acceptance notices.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `invitations` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/companies/{companyId}/invitations` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/invitations` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `acceptInvitation` | Mutating | `full_name`, `password`, `token` |
| `validateInvitationToken` | Read-only | `token` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/companies/{companyId}/invitations` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/companies/{companyId}/invitations` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/companies/{companyId}/invitations/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/companies/{companyId}/invitations/{id}/resend` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `invitation` (view, create, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`, `CapSystemLookup`, `CapUserWrite`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `company_invitations`
- **Personal Data (`PersonalData`) Tables**: None declared

---
sidebar_position: 1
---

# POS Session Module

Documentation for the `pos_session` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `pos_session` module manages POS terminal hardware pairing, cashier PIN/badge authentication, staff clock-in/out at the register, and POS IP/security policies.

### Terminal Pairing & Cashier Authentication

- **Device Pairing (`pos_devices`)**: Generates short-lived pairing links (`POST /api/v1/auth/device-link/generate`), claims device fingerprints (`POST /api/v1/public/auth/device-link/claim`), and binds terminals (`POST /api/v1/pos/device/bind`) within workspace `till_limit` entitlements.
- **Cashier PIN/Badge Sessions**: Authenticates staff quickly via badge or PIN (`POST /api/v1/public/pos/sessions/cashier-login`), issues/refreshes scoped cashier session tokens (`POS_SESSION_TTL_MINUTES`), enforces PIN lockout policies (`CapPOSPinLocks`), and supports clock-in/out right from the terminal (`POST /api/v1/public/pos/sessions/clock`).
- **Terminal Security**: Enforces per-tenant POS IP allowlists and device TTLs (`pos_tenant_security`) failing closed on database/decode errors.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `pos_session` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/pos_session` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/auth/device-link/generate` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/device-link/revoke` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/auth/device-link/status` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/pos/device/bind` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/pos/device/unbind` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/pos/devices` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/pos/tenant-security` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/pos/tenant-security` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/public/auth/device-link/claim` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/device/cashier-bundle` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/pos/device/me` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/device/verify` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/sessions/cashier-login` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/sessions/cashier-logout` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/sessions/cashier-refresh` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/pos/sessions/clock` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `pos` (view); `posdevice` (view, create, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapPOSPinLocks`
- **Requires**: `CapAuthorization`, `CapUserLookup`
- **Uses (Optional)**: `CapHRTillClock`, `CapHRTillStaff`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: None
- **Personal Data (`PersonalData`) Tables**: None declared

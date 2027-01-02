---
sidebar_position: 1
---

# AI Module

Documentation for the `ai` backend module in **linear-erp** (Automation & AI suite).

## Overview

The `ai` module powers the workspace AI Assistant, natural-language report planning, bill/receipt extraction, image generation, and ML prediction visibility across the ERP.

### Core Capabilities

- **Conversational ERP Assistant (`/api/v1/ai/assistant`, `/api/v1/ai/chat`)**: Answers plain-language questions about sales, cash, customers, stock, and ledger balances by invoking read-only ERP report tools (`PlanReport`, `AssistantLookups`) scoped strictly to the caller's permissions and company.
- **Natural-Language Report Planner (`/api/v1/ai/report`)**: Translates questions into structured report queries against registered report datasets and cites the exact underlying reports used.
- **Bill Extraction (`/api/v1/ai/bill`, `/api/v1/ai/bill/files`)**: Parses uploaded supplier bills and receipt scans into structured draft line items and tax totals.
- **ML Predictions Reader (`/api/v1/ai/predictions`, `/api/v1/ai/predictions/summary`)**: Exposes predictions written to `erp.ml_predictions` by the `linearml-erp` Python service, gated per prediction task resource.
- **Provider Routing & Quotas**: Dispatches requests to configured LLM providers (Gemini, OpenAI, or Anthropic) while reserving and enforcing monthly per-tenant quotas (`ai_tenant_quotas`, `ai_usage_monthly`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `ai` |
| **Suite** | Automation & AI (`automation`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/ai` |
| **Frontend Module(s)** | Assistant (`/erp/assistant`) |
| **Source Directory** | `backend/internal/modules/ai` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/ai/assistant` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/ai/assistant` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/ai/bill` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/ai/bill/files` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/ai/chat` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/ai/predictions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/ai/predictions/summary` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/ai/report` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapAI`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `ai_tenant_quotas`, `ai_usage_monthly`, `ml_predictions`
- **Personal Data (`PersonalData`) Tables**: None declared

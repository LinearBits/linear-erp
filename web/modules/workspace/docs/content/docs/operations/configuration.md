---
sidebar_position: 2
---

# Configuration & Environment Reference

When embedded in LinearBits, ERP settings are read from the host environment (`backend/internal/platform/config/config_raw.go`).

## Suite & Feature Toggles

| Variable | Default | Effect |
| --- | --- | --- |
| `ERP_ENABLED` | `auto` | `auto` mounts when ERP tables exist; `true` fails boot if mount fails; `false` keeps ERP unmounted. |
| `VITE_ERP_SUITES` | all suites | Comma-separated suites bundled into the web app (`commerce,supply,finance,people,crm-ops,analytics,automation`; `kernel` always stays). |
| `LINEARBITS_REQUIRE_ERP_SOURCE` | unset | `1` causes host web builds to fail if `../linear-erp` is absent. |
| `TENANT_TOGGLEABLE_PLUGINS` | empty (shop `*`) | Optional modules workspace admins may re-enable beyond plan defaults (`*` allows all). |
| `ERP_API_DOCS_ENABLED` / `API_DOCS_ENABLED` | `false` | Serves `/docs` and `/openapi.json` on the host/standalone API. |

## Core Security, Storage, Mail & Jobs

| Variable | Notes |
| --- | --- |
| `APP_ENV`, `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEY_PREVIOUS` | Required in staging/production; `APP_ENCRYPTION_KEY` seals SMTP passwords, OIDC secrets, and till PINs. |
| `DATABASE_URL`, `OWNER_DATABASE_URL`, `RLS_BYPASS_DATABASE_URL` | Separate runtime (`NOSUPERUSER NOBYPASSRLS`), owner (migrations/seeds), and cross-tenant bypass roles. |
| `REDIS_URL`, `REDIS_REQUIRED` | Enables shared multi-instance rate limits, cache, idempotency, and pub/sub (falls back to PostgreSQL `LISTEN`/`NOTIFY` and tables). |
| `STORAGE_PROVIDER`, `FILE_UPLOAD_MAX_MB`, `ATTACHMENT_MAX_MB` | `local` or `s3`; default `50` MB general uploads, `20` MB private record attachments. |
| `OUTBOX_POLL_INTERVAL_MS`, `JOBS_ON_HOLD` | Controls domain event drain cadence (`5000` ms) and paused scheduled jobs. |
| `POS_DEVICE_TTL_DAYS`, `POS_SESSION_TTL_MINUTES`, `POS_NETWORK_PRINTER` | Terminal pairing lifetime (`30`d), cashier inactivity TTL (`30`m), and local-shop LAN printing (`9100–9109`). |
| `WORKSPACE_MAIL_DAILY_LIMIT`, `MAIL_RESERVED_SENDER_NAMES` | Daily shared-sender limit (`2000`) and look-alike brand sender protection. |
| `AI_PROVIDER`, `GEMINI_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY` | Enables AI assistant, report planning, and bill extraction. |

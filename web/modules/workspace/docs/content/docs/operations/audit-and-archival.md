---
sidebar_position: 4
---

# Audit Log, Retention & Archival

`audit_logs` maintains an immutable ledger of administrative, security, and record-level changes across every workspace.

## Retention Rules

- **Default Retention (`AUDIT_RETENTION_DAYS`)**: `2,557` days (7 years), minimum `365` days.
- **Workspace Override (`tenants.audit_retention_days`)**: Configurable under **Access → Security → Audit log** between `365` and `36,500` days; takes precedence over the server default.
- **Append-Only Protection**: Database trigger `public.audit_logs_append_only` rejects `UPDATE` and `DELETE` from standard runtime roles. Only scheduled purge/archive functions, account erasure scrubbing, and completed GDPR privacy requests (`redact_erased_person`) modify or scrub records.

## Security Audit Events

Security-sensitive mutations write synchronous transactional audit rows (refusing the change if audit insertion fails, and never logging secrets): `ApiKey`, `IPAllowlist`, `SignInRules`, `SingleSignOn`, `WorkspacePolicy`, `Module`, and `Webhook`.

## Cold Archival (`audit_logs_archive`)

- Enabled via `ARCHIVAL_ENABLED=true`, `ARCHIVAL_RETENTION_DAYS` (`365`), `ARCHIVAL_INTERVAL_HOURS` (`24`), and `ARCHIVAL_TABLES` (`audit_logs`).
- Both `audit_logs` and `audit_logs_archive` unify cleanly behind the `audit_log_history` view so the Audit Log UI and exports inspect live and archived entries together (`TestAuditRelationsHaveTheSameColumns` keeps schemas aligned).

---
sidebar_position: 5
---

# Backups, Workspace Export & Erasure

Linear ERP provides explicit operator safeguards for backup freshness, workspace data portability, soft-delete grace periods, and GDPR/privacy compliance.

## Backups & Soft-Delete Retention

- **Backup Freshness Monitoring (`BACKUP_MAX_AGE_HOURS`)**: External backups log completions to `backup_runs`; the app warns operators if no verified backup exists within `192` hours (`36` hours in `SINGLE_UNIT` mode).
- **Soft Deletes (`SOFT_DELETE_RETENTION_DAYS`)**: Purged after `90` days by default.
- **Workspace Exports (`WORKSPACE_EXPORT_KEEP_DAYS`)**: Owner-requested full workspace bundles remain downloadable for `7` days.

## Workspace Deletion & Erasure (`WORKSPACE_ERASURE_ENABLED`)

- Deleting a workspace immediately closes access while retaining data during `WORKSPACE_DELETION_GRACE_DAYS` (`30` days default, configurable `7–365`).
- Owners can self-restore from the workspace picker until the deadline; operators can restore or place legal/dispute **erasure holds** from `/admin/erp`.
- Only when `WORKSPACE_ERASURE_ENABLED=true` does the `03:40 UTC` nightly job permanently erase expired workspaces (preserving minimal deletion/billing audit stubs).

## Customer & Employee Privacy Requests (`personaldata`)

Every table referencing customers, employees, or users must declare `PersonalData` rules (`TestPersonalData_InEveryTable`). Exports (`Art. 20`) assemble portable data packages while erasures (`Art. 17`) redact names/contacts after statutory retention windows (`Document` date rules) without altering financial ledger amounts.

# Audit log: what it keeps, for how long, and the archive

`audit_logs` records who changed what. This page covers how long entries stay, who can change them, and how old ones move to `audit_logs_archive`.

## How long entries are kept

| Rule | Value |
| --- | --- |
| Standard period | 7 years (`AUDIT_RETENTION_DAYS`, default 2,557 days) |
| A workspace's own period | **Access → Security → Audit log**, saved in `tenants.audit_retention_days` |
| Shortest period, for both | 365 days |
| Longest period for a workspace | 36,500 days |

The nightly retention job deletes entries past their workspace's period through `purge_audit_logs`, from both tables. A workspace's own period wins over the server's, in either direction. `public.cleanup_old_audit_logs` is still there and follows the same rules.

A shorter period takes effect the next night, and the entries it deletes do not come back.

## Entries cannot be changed

A trigger (`public.audit_logs_append_only`) refuses `UPDATE` and `DELETE` on both tables from the roles the server connects as. Four things are still possible:

- **Archive and purge** run as functions owned by the database owner.
- **Erasing a person's account** clears `actor_profile_id`, `actor_email`, `user_email`, `user_name`, `ip_address` and `user_agent`, and removes fields from the copy of a moderated comment. None of these can be set to another value.
- **Erasing a customer or a former employee** (a privacy request) replaces their name and empties the declared fields in entries about their records. The function that does it accepts only a completed request of the caller's workspace, and the erasure writes an entry of its own.
- **The database owner** can change anything. Migrations, restores and backups connect as the owner, so keep that connection out of the server's settings.

Local development usually connects as the owner, and the trigger does not hold it back.

## What records a security change

These write one entry in the transaction that makes the change. If the entry cannot be written, the change is not made. A save that changes nothing writes nothing, and secrets are never copied into an entry.

| Change | Record type |
| --- | --- |
| API key created, replaced or deleted | `ApiKey` |
| Address allow-list | `IPAllowlist` |
| Accepted ways to sign in and how long a sign-in counts | `SignInRules` |
| Single sign-on settings | `SingleSignOn` |
| Two-step sign-in and audit log period | `WorkspacePolicy` |
| Module switched on or off by a person | `Module` |
| Webhooks | `Webhook` |

A module that a plan change or first setup switches is not a person's switch and writes no `Module` entry.

## The archive

The archive keeps the live table small. It is off by default and does not change how long entries are kept.

| Setting | Default | Effect |
| --- | --- | --- |
| `ARCHIVAL_ENABLED` | `false` | Turns the job on. |
| `ARCHIVAL_RETENTION_DAYS` | `365` | Entries older than this move. |
| `ARCHIVAL_INTERVAL_HOURS` | `24` | How often the job runs. |
| `ARCHIVAL_TABLES` | `audit_logs` | Tables to archive, separated by commas. Each needs a `<table>_archive` table with the same columns. |

The audit log screen, its export and the operator console read the view `audit_log_history`, which joins both tables, so an archived entry looks like any other. The view leaves out `deleted_at`, because the release before it takes any relation with that column for a table to clean up. Each workspace sees only its own.

The job appears in the health tab of the operator console with its last run and a **Run now** button. A table without an archive table fails the run and names the table.

## Adding a column

A migration that adds a column to `audit_logs` must add it to `audit_logs_archive` and to the view `audit_log_history`. `TestAuditRelationsHaveTheSameColumns` fails when they differ.

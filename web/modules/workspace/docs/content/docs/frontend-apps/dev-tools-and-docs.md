---
sidebar_position: 4
---

# Developer Tools & Docs Library

Two workspace utilities work both inside an active company workspace and standalone without a company workspace:

## Developer Tools (`/erp/dev-tools`)

- **Cron Expression Builder**: Interactive builder, human-readable schedule explainer, and next-run previews.
- **Epoch & Timestamp Converter**: Converts Unix seconds/milliseconds, ISO 8601 strings, and local/UTC timestamps.
- **UUID / GUID Forge**: Generates and inspects UUID v4/v7 identifiers.
- **Cloud Sync (`erp-dev-tools`)**: Saves pinned expressions, timestamps, and snippets to PostgreSQL via `host.state`.

## Docs Library (`/erp/docs`)

- **Multi-Section Library (`/erp/docs`)**: Organizes architecture, all 56 backend modules, suites, API reference, operations, frontend apps, add-ons, and ML docs in Cards or List views.
- **Client-Side Full-Text Search (`/erp/docs/search`)**: Supports instant heading/body ranking, exact phrases, headings-only filtering, section grouping, pagination, and `j`/`k`/`Enter` keyboard navigation.
- **Reader & Knowledge Base Bridge (`/erp/docs/read/*`)**: Features collapsible section trees, filtered "On this page" heading outlines, Shiki syntax highlighting, cloud-synced bookmarks (`erp-docs/bookmarks.v1`), and one-click **Add to Knowledge Base** publishing (`Document` creation).

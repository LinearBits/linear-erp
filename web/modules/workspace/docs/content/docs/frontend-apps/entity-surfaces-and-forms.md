---
sidebar_position: 2
---

# Entity Surfaces, Presets & Custom Fields

Standard ERP screens are declared declaratively with `defineEntitySurface(...)` inside `module.ts` and rendered by `EntityTablePage` and `EntityForm`.

## Capabilities of Every Entity Surface

- **URL-Synced Queries (`?status=&q=&sort=&page=&record=`)**: Filtered lists, active status tabs, sort order, and open detail sheets are shareable links. `/` focuses search, `n` creates a record, and `,` / `.` step through pages.
- **Optimistic Concurrency & Field-Level RBAC**: Forms send only modified fields plus `__if_updated_at` (`412` on concurrent edits) and automatically omit `hiddenFields` or lock `readOnlyFields` reported by bootstrap.
- **Dynamic Defaults, Presets & Starters**: Fields support `defaultValue`, `defaultFrom` (`today`, `weekStart`, `monthStart`, `yearStart`, `currentYear`, `companyCurrency`, `companyTimezone`), `suggestions`, `autoSelect` (`default` / `sole`), `EntityFormPreset[]` quick-fill chips, and `EntityStarterTemplate[]` galleries.
- **Lifecycle Actions & Review Mode**: Record actions (`actions`) validate allowed `from` statuses, prompt for confirmations or reasons (`ReasonRequired`), and support `?view=review` master-detail queues.
- **Custom Fields (`custom_fields`)**: Company-defined text, number, date, boolean, and choice fields render automatically in forms, detail sheets, imports, and list filters (`custom_fields.<key>`).

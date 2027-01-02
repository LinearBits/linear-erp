---
sidebar_position: 6
---

# Permissions, Roles & Separation of Duties

Authorization combines up to **10 company role assignments per member**, field-level permissions (`hiddenFields`, `readOnlyFields`), branch data scoping (`company`, `locations`, `own`), explicit restrictions ("Never allow"), and segregation-of-duties checks.

## Built-In Role Hierarchy & Discount Ceilings

Lower rank number indicates higher privilege during role assignment escalation checks (`setup_admin` is deprioritized during active display-role selection).

| Role Code | Assignment Rank | Max Discount Limit |
| --- | --- | --- |
| `platform_admin` | 0 | 100% |
| `setup_admin` | 0 | — |
| `owner` | 1 | — |
| `tenant_admin` | 1 | 100% |
| `admin` | 2 | — |
| `company_admin` | 2 | 100% |
| `kb_admin` | 3 | — |
| `manager` | 3 | 50% |
| `inventory_manager` | 4 | — |
| `kb_editor` | 4 | — |
| `supervisor` | 4 | 25% |
| `accountant` | 5 | — |
| `cashier` | 5 | 10% |
| `kb_author` | 5 | — |
| `kb_reviewer` | 5 | — |
| `pos_cashier` | 5 | 10% |
| `pos_user` | 5 | 10% |
| `sales_rep` | 5 | 15% |
| `inventory_clerk` | 6 | — |
| `inventory_staff` | 6 | — |
| `read_only` | 7 | — |
| `viewer` | 7 | — |
| `customer` | 8 | — |

## Action Aliases (`packages/erp-shared` ↔ `authcore`)

| Alias | Canonical Action |
| --- | --- |
| `destroy` | `delete` |
| `list` | `view` |
| `modify` | `edit` |
| `post` | `create` |
| `read` | `view` |
| `remove` | `delete` |
| `show` | `view` |
| `submit` | `create` |
| `update` | `edit` |
| `write` | `edit` |

## Server-Enforced Data Scope Entities

Record ownership (`own`) and branch (`locations`) filters are enforced server-side on: `employee`, `salesorder`, `invoice`, `recurringinvoice`, plus branch-scoped records carrying `warehouse_id` or branch columns.

## Separation of Duties (`auth/duties`)

`permission_pairs` records pairs of conflicting rights (such as creating a vendor and paying that vendor). Assigning or editing roles emits warnings without hard-blocking, and signed-off compliance snapshots are stored in `access_reviews`.

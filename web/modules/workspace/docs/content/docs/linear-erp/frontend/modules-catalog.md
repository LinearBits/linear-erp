---
sidebar_position: 5
---

# Frontend Modules & Imported Apps

All **45 frontend modules** live under `web/modules/<domain>/<id>/` in `linear-erp` (where `<domain>` matches the manifest `category` in lower case). Every manifest declares its `suite` (`kernel`, `commerce`, `supply`, `finance`, `people`, `crm-ops`, `analytics`, `automation`), `scope`, `backendModules`, `entities`, `pages`, and `recordExtensions`.

## Complete Module Directory (45 Modules)

### Overview (`category: Overview`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `assistant` | Assistant | `/erp/assistant` | `analytics` | 2 | `ai` |
| `dashboard` | Dashboard | `/erp/dashboard` | `analytics` | 4 | `core_dashboard` |
| `reports` | Reports | `/erp/reports` | `analytics` | 6 | `reports` |

### Sales (`category: Sales`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `b2b` | B2B | `/erp/b2b` | `commerce` | 1 | `b2b` |
| `commissions` | Commissions | `/erp/commissions` | `people` | 1 | `commissions` |
| `pos` | Point of sale | `/erp/pos` | `commerce` | 14 | `pos` |
| `price-tags` | PriceTag Studio | `/erp/price-tags` | `commerce` | 6 | none (local + cloud sync) |
| `promotions` | Promotions | `/erp/promotions` | `commerce` | 2 | `promotions` |
| `returns` | Returns | `/erp/returns` | `commerce` | 3 | `returns`, `rma` |
| `sales` | Sales | `/erp/sales` | `commerce` | 13 | `sales`, `reports` |
| `subscriptions` | Subscriptions | `/erp/subscriptions` | `crm-ops` | 1 | `subscriptions` |
| `tips` | Tips | `/erp/tips` | `people` | 2 | `tips` |

### Customers (`category: Customers`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `bookings` | Bookings | `/erp/bookings` | `crm-ops` | 2 | `bookings` |
| `customers` | Customers | `/erp/customers` | `crm-ops` | 8 | `customers` |
| `giftcards` | Gift cards | `/erp/giftcards` | `commerce` | 1 | `giftcards` |
| `loyalty` | Loyalty | `/erp/loyalty` | `commerce` | 1 | `loyalty` |
| `memberships` | Memberships | `/erp/memberships` | `crm-ops` | 1 | `memberships` |
| `reservations` | Reservations | `/erp/reservations` | `crm-ops` | 1 | `reservations` |

### Finance (`category: Finance`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `assets` | Fixed assets | `/erp/assets` | `finance` | 1 | `assets` |
| `budgeting` | Budgeting | `/erp/budgeting` | `finance` | 5 | `budgeting`, `forecasting` |
| `finance` | Finance | `/erp/finance` | `finance` | 36 | `finance` (`accounting`) |
| `purchasing` | Purchasing | `/erp/purchasing` | `supply` | 10 | `purchasing`, `vendors` |
| `tax` | Tax | `/erp/tax` | `finance` | 1 | `tax` |

### People (`category: People`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `benefits` | Benefits | `/erp/benefits` | `people` | 1 | `benefits` |
| `hr` | HR | `/erp/hr` | `people` | 12 | `hr` |
| `payroll` | Payroll | `/erp/payroll` | `people` | 10 | `payroll` |
| `performance` | Performance | `/erp/performance` | `people` | 1 | `performance` |
| `recruitment` | Recruitment | `/erp/recruitment` | `people` | 5 | `recruitment` |
| `scheduling` | Staff scheduling | `/erp/scheduling` | `people` | 3 | `scheduling` |
| `timesheets` | Timesheets | `/erp/timesheets` | `people` | 2 | `timesheets` |
| `training` | Training | `/erp/training` | `people` | 1 | `training` |

### Operations (`category: Operations`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `catalog` | Catalog | `/erp/catalog` | `commerce` | 8 | `catalog` |
| `events` | Events | `/erp/events` | `crm-ops` | 1 | `events`, `ticketing` |
| `inventory` | Inventory | `/erp/inventory` | `supply` | 20 | `inventory`, `receiving` |
| `operations` | Operations | `/erp/operations` | `analytics` | 5 | `export` (cross-suite hub) |
| `support` | Support | `/erp/support` | `crm-ops` | 4 | `support`, `tickets` |

### Automation (`category: Automation`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `dev-tools` | Developer tools | `/erp/dev-tools` | `automation` | 5 | none (standalone tool) |
| `edge-functions` | Edge functions | `/erp/edge-functions` | `automation` | 1 | `edge_functions` |
| `workflow` | Workflows | `/erp/workflow` | `automation` | 9 | `workflow` |

### Workspace (`category: Workspace`)

| Module ID | Title | Route | Suite | Pages | Backend Modules |
| --- | --- | --- | --- | --- | --- |
| `access` | People and access | `/erp/access` | `kernel` | 18 | `auth`, `apikeys`, `invitations`, `billing` |
| `collaboration` | Collaboration | `/erp/collaboration` | `crm-ops` | 6 | `collaboration` |
| `docs` | Docs library | `/erp/docs` | `kernel` | 3 | none (bundled Markdown) |
| `knowledge` | Knowledge | `/erp/knowledge` | `crm-ops` | 3 | `knowledge` |
| `settings` | Settings | `/erp/settings` | `kernel` | 19 | `system` |
| `templates` | Templates | `/erp/templates` | `automation` | 6 | `templates` |

Notice how frontend categories (`category`) reflect user workflows (for example, `purchasing` appears under **Finance** while belonging to the `supply` suite, and `tips` appears under **Sales** while belonging to the `people` suite).

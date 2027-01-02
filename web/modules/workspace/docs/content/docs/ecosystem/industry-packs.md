---
sidebar_position: 2
---

# Industry Starter Packs

`@linearbits/industry-packs` provides **13 curated starter packs** and **33 reusable bundles** so a newly created workspace can enable the right apps, receipt layouts, draft business rules, and switched-off workflows in a single idempotent action (**Templates → Industry packs**).

## The 13 Packs

| Pack ID | Name | Key Enabled Apps |
| --- | --- | --- |
| `pack.retail` | Retail starter pack | `pos`, `inventory`, `sales`, `promotions`, `loyalty`, `returns` |
| `pack.fnb` | F&B / café starter pack | `pos`, `inventory`, `sales`, `promotions`, `tips` |
| `pack.wholesale` | Wholesale starter pack | `pos`, `inventory`, `sales`, `purchasing`, `vendors`, `customers`, `b2b` |
| `pack.ecommerce` | Online store starter pack | `catalog`, `inventory`, `sales`, `promotions`, `returns`, `rma`, `tax`, `subscriptions`, `support` |
| `pack.services` | Appointments & hospitality pack | `pos`, `sales`, `bookings`, `reservations`, `customers`, `loyalty`, `tips`, `support` |
| `pack.grocery` | Grocery and convenience pack | `pos`, `inventory`, `sales`, `purchasing`, `vendors`, `promotions` |
| `pack.fashion` | Clothing and shoes pack | `pos`, `inventory`, `sales`, `catalog`, `promotions`, `loyalty`, `returns` |
| `pack.electronics` | Electronics shop pack | `pos`, `inventory`, `sales`, `catalog`, `returns`, `rma`, `support` |
| `pack.pharmacy` | Pharmacy counter pack | `pos`, `inventory`, `sales`, `purchasing`, `vendors` |
| `pack.restaurant` | Restaurant pack | `pos`, `inventory`, `sales`, `reservations`, `tips`, `hr`, `scheduling` |
| `pack.repair` | Repair and workshop pack | `pos`, `inventory`, `sales`, `customers`, `finance`, `bookings`, `support` |
| `pack.office` | Office and consulting pack | `sales`, `customers`, `finance`, `timesheets` |
| `pack.team` | Team and payroll pack | `hr`, `payroll`, `timesheets`, `scheduling` |

Every apply reports `applied`, `already present`, or `skipped` per item; workflows arrive switched off and rules arrive as drafts so administrators review before going live.

---
sidebar_position: 6
---

# Public Customer Pages & Online Ordering

Companies can opt in to customer-facing portals that work without requiring customers to create a LinearBits account. All public portals start **off by default** and omit LinearBits app chrome (`web/src/shell/companyPage.ts`).

| Route | Backend Owner | Turned On In | Capability |
| --- | --- | --- | --- |
| `/erp/book/<link>` | `bookings` | Settings / Bookings → Online booking | Visitors browse available service times, book appointments, reschedule, or cancel using opaque visit tokens. |
| `/erp/shared#<token>` | `sales` | Settings → Sales & CRM → Links for customers | Shareable revocable links (30-day default expiry) for quotations (accept/decline), orders, invoices (view/pay/PDF), credit notes, and statements. |
| `/erp/my/<link>` | `customers` | Customers → Customer page | Customers enter their card email to receive a one-time 1-hour session link to view invoices, orders, POS purchases, points, and support tickets. |
| `/erp/order/<link>` & `/erp/order/status#<token>` | `pos` (`online`) | POS → Online ordering | Public menu & ordering page with live order status tracking and till notifications. |

Secret tokens travel only in URL fragments (`#...`) or POST bodies so web server access logs never record bearer links, and the database stores only cryptographic hashes.

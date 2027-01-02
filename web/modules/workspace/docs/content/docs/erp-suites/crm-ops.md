---
sidebar_position: 7
---

# CRM & Service Operations Suite

Customer CRM, dynamic segments & campaigns, appointment bookings, table reservations, events & ticketing, memberships, subscriptions, helpdesk tickets, support cases, tasks, and knowledge base.

## Backend Modules (11)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`bookings`](../linear-erp/backend/modules/bookings.md) | Appointment Bookings | 2 | 12 | Bookable services and the customer appointments made for them |
| [`collaboration`](../linear-erp/backend/modules/collaboration.md) | Collaboration | 3 | 2 | Tasks, task templates and comments on any record, with mentions and pins. |
| [`customers`](../linear-erp/backend/modules/customers.md) | Customers | 7 | 36 | Customer profiles, groups, segments and contact management. |
| [`events`](../linear-erp/backend/modules/events.md) | Event Management | 2 | 5 | Events and their sessions, from draft to published and completed |
| [`knowledge`](../linear-erp/backend/modules/knowledge.md) | Knowledge Base | 3 | 0 | Knowledge base articles with review, version history and reading-list bookmarks. |
| [`memberships`](../linear-erp/backend/modules/memberships.md) | Member Management | 2 | 7 | Membership tiers and the customers enrolled in them |
| [`reservations`](../linear-erp/backend/modules/reservations.md) | Table Reservations | 2 | 9 | Table layouts and the reservations booked against them |
| [`subscriptions`](../linear-erp/backend/modules/subscriptions.md) | Subscription Billing | 2 | 4 | Subscription plans and the customers subscribed to them |
| [`support`](../linear-erp/backend/modules/support.md) | Customer Support | 2 | 3 | Customer support cases and a library of help articles |
| [`ticketing`](../linear-erp/backend/modules/ticketing.md) | Event Ticketing | 2 | 3 | Ticket types for events and the tickets issued against them |
| [`tickets`](../linear-erp/backend/modules/tickets.md) | Helpdesk Tickets | 2 | 5 | Helpdesk tickets and their comment threads |

## Frontend Modules (9)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `bookings` | Bookings | `/erp/bookings` | 2 | `bookings` |
| `collaboration` | Collaboration | `/erp/collaboration` | 6 | — |
| `customers` | Customers | `/erp/customers` | 8 | `customers` |
| `events` | Events | `/erp/events` | 1 | `events`, `ticketing` |
| `knowledge` | Knowledge | `/erp/knowledge` | 3 | — |
| `memberships` | Memberships | `/erp/memberships` | 1 | `memberships` |
| `reservations` | Reservations | `/erp/reservations` | 1 | `reservations` |
| `subscriptions` | Subscriptions | `/erp/subscriptions` | 1 | `subscriptions` |
| `support` | Support | `/erp/support` | 4 | `support`, `tickets` |

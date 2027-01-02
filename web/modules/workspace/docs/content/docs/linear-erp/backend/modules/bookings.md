---
sidebar_position: 1
---

# Appointment Bookings Module

Documentation for the `bookings` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `bookings` module manages bookable customer services, staff appointments, cancellation/no-show fee policies, email confirmations, and public self-service booking portals.

### Scheduling, Cancellations & Public Booking

- **Services & Appointments (`BookingService`, `Appointment`)**: Defines service duration, price, and concurrent slot capacity alongside scheduled customer appointments (`scheduled`, `confirmed`, `completed`, `cancelled`, `no_show`).
- **Cancellation & No-Show Policies**: Evaluates the company's `bookings.cancellation_policy` business rule on `cancelBooking`, `cancelBookingForCustomer`, or missed-appointment handling. `settleBookingCancellation` raises fee invoices or refunds deposits via `CapSalesBookingRefunds`.
- **Online Booking (`/erp/book/<link>`, `bookings/online`)**: Optional public booking pages (`booking_pages`, `booking_visits`) let visitors pick open slots with chosen staff via `/api/v1/public/booking-pages/{link}` and manage their visit with opaque tokens.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `bookings` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/bookings`) |
| **Frontend Module(s)** | Bookings (`/erp/bookings`) |
| **Source Directory** | `backend/internal/modules/bookings` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `BookingService` | `booking_services` | Read / Write | 22 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |
| `Appointment` | `appointments` | Read / Write | 54 | `draft`, `scheduled`, `confirmed`, `completed`, `cancelled`, `no_show` (default: `scheduled`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `service_id`, `staff_id`, `appointment_start`, `invoice_id`, `sale_id`, `cancellation_status` | `id`, `name`, `created_at`, `updated_at`, `appointment_start`, `appointment_end` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `confirmBooking` | Mutating | `id` |
| `cancelBooking` | Mutating | `cancelled_by`, `id`, `reason` |
| `cancelBookingForCustomer` | Mutating | `id`, `reason` |
| `markNoShow` | Mutating | `id` |
| `completeBooking` | Mutating | `batches`, `id`, `serial_numbers`, `warehouse_id` |
| `billBooking` | Mutating | `batches`, `id`, `serial_numbers`, `warehouse_id` |
| `getBookingCancellation` | Read-only | `id` |
| `settleBookingCancellation` | Mutating | `id`, `outcome`, `reason`, `register_id`, `session_id` |
| `listAppointmentMessages` | Read-only | `id` |
| `getBookingPage` | Read-only | — |
| `saveBookingPage` | Mutating | `days_ahead`, `hours`, `link`, `message`, `notice_hours`, `open`, `service_ids`, `slot_minutes`, `staff_ids` |
| `replaceBookingPageLink` | Mutating | — |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/bookings/status` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/public/booking-pages/{link}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/booking-pages/{link}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/booking-pages/{link}/times` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/booking-visits/cancel` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/booking-visits/move` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/booking-visits/times` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/booking-visits/view` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `appointment` (view, create, edit, delete); `bookingservice` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `bookings.cancellation_policy` (**Booking cancellation policy**) — What it costs to give up a booked time: a fee, the part that goes back, or a refusal. What a customer's own late move costs is owed once they call it off. The built-in version is an example: only your own charges, keeps money back or refuses.

## Capabilities, Events & Tables

- **Provides**: `CapBookingBilling`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapBookingRefunds`, `CapHRCalendar`, `CapInventoryStock`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `appointments`, `booking_pages`, `booking_services`
- **Personal Data (`PersonalData`) Tables**: `appointments`

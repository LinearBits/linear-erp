---
sidebar_position: 1
---

# Customers Module

Documentation for the `customers` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `customers` module owns customer profiles, groups, dynamic customer segments, marketing email campaigns, enquiries, collection follow-up logs, and passwordless customer self-service portals.

### CRM, Segmentation, Campaigns & Customer Portal

- **Profiles, Contacts & Merging (`Customer`, `customer_contacts`, `customer_consents`)**: Stores addresses, tax IDs, credit limits, and designated invoice/statement recipients. `mergeCustomers` atomically reassigns every declared `CustomerRecords` table across all modules in one transaction.
- **Enquiries & Follow-Ups (`CustomerEnquiry`, `CustomerInteraction`)**: Captures prospects before they become customers (`convertEnquiry` creates a customer + quotation draft via `sales.quotation_drafts`; `settleEnquiry` marks won/lost; `listFollowUps` joins enquiries with collection promises).
- **Dynamic Segments & Email Campaigns (`CustomerSegment`, `CustomerCampaign`)**: Rules (`setSegmentRules`, refreshed nightly) populate `customer_segment_members`; campaigns send sanitized markup (`mailmarkup`) in batches through the company's own SMTP server with optional open/click tracking (`customer_campaign_links`) and one-click unsubscribe (`/api/v1/public/stop-emails`).
- **Self-Service Customer Portal (`/erp/my/<link>`, `customers/customerpage`)**: Allows verified customers to request a one-time emailed link to view their invoices, orders, POS purchases, loyalty balance, and support tickets for one hour without creating an account.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `customers` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Customers (`/erp/customers`) |
| **Source Directory** | `backend/internal/modules/customers` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `customer` | `customers` | Read / Write | 89 | `active`, `inactive`, `vip`, `blocked` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email`, `phone`, `barcode`, `is_active`, `tax_exempt` | `id`, `name`, `created_at`, `updated_at`, `full_name`, `account_balance` |
| `customergroup` | `customer_groups` | Read / Write | 17 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `customersegment` | `customer_segments` | Read / Write | 31 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `customer_count` |
| `customertransaction` | `customer_transactions` | Read-only | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id` | `id`, `name`, `created_at`, `updated_at`, `transaction_date` |
| `customerinteraction` | `customer_interactions` | Read / Write | 33 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `customerenquiry` | `customer_enquiries` | Read / Write | 31 | `new`, `contacted`, `quoted`, `won`, `lost` (default: `new`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `owner_id`, `source`, `customer_id`, `next_step_on` | `id`, `name`, `created_at`, `updated_at`, `next_step_on`, `expected_value` |
| `customercampaign` | `customer_campaigns` | Read / Write | 26 | `draft`, `sending`, `sent`, `stopped` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `segment_id` | `id`, `name`, `created_at`, `updated_at`, `started_at`, `people_count` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getCustomer` | Read-only | `company_id`, `id`, `tenant_id` |
| `listInteractions` | Read-only | `company_id`, `entity_id`, `entity_type`, `page`, `size`, `tenant_id` |
| `logInteraction` | Mutating | `body`, `channel`, `company_id`, `direction`, `entity_id`, `entity_type`, `follow_up_at`, `metadata`, `outcome`, `performed_by`, `performed_by_name`, `shared_with_customer` (+2 more) |
| `issueGoodwillStoreCredit` | Mutating | `amount`, `company_id`, `customer_id`, `idempotency_key`, `reason` |
| `getCustomerInsights` | Read-only | `days`, `limit` |
| `listCustomerConsents` | Read-only | `customer_id` |
| `recordCustomerConsent` | Mutating | `customer_id`, `granted`, `kind`, `source` |
| `listCustomerContacts` | Read-only | `customer_id` |
| `saveCustomerContact` | Mutating | `customer_id`, `email`, `gets_invoices`, `id`, `name`, `phone`, `role` |
| `removeCustomerContact` | Mutating | `customer_id`, `id` |
| `findDoubleCustomers` | Read-only | — |
| `previewCustomerMerge` | Read-only | `join_id`, `keep_id` |
| `mergeCustomers` | Mutating | `join_id`, `keep_id` |
| `findEnquiryCustomers` | Read-only | `enquiry_id` |
| `convertEnquiry` | Mutating | `customer_id`, `enquiry_id`, `quotation` |
| `settleEnquiry` | Mutating | `enquiry_id`, `outcome`, `reason` |
| `listFollowUps` | Read-only | `days`, `limit`, `mine`, `offset` |
| `finishFollowUp` | Mutating | `id`, `kind`, `next_step`, `next_step_on` |
| `setSegmentRules` | Mutating | `match`, `rules`, `segment_id` |
| `previewSegmentRules` | Read-only | `match`, `rules` |
| `refreshSegment` | Mutating | `segment_id` |
| `listSegmentMembers` | Read-only | `limit`, `offset`, `segment_id` |
| `listSegmentChoices` | Read-only | — |
| `previewCampaign` | Read-only | `segment_id` |
| `previewCampaignMail` | Read-only | `campaign_id` |
| `getCampaignProgress` | Read-only | `campaign_id` |
| `listCampaignPeople` | Read-only | `campaign_id`, `limit`, `offset`, `read`, `status` |
| `sendCampaignTest` | Mutating | `campaign_id` |
| `startCampaign` | Mutating | `campaign_id` |
| `stopCampaign` | Mutating | `campaign_id` |
| `getCustomerPage` | Read-only | — |
| `saveCustomerPage` | Mutating | `message`, `open` |
| `replaceCustomerPageLink` | Mutating | — |
| `sendCustomerPageLink` | Mutating | `customer_id` |
| `listCustomerPageVisits` | Read-only | `customer_id` |
| `endCustomerPageVisits` | Mutating | `customer_id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/public/campaign-mail/l/{link}/{token}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/campaign-mail/o/{token}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/customer-pages/{link}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-pages/{link}/send` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/document` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/leave` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/open` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/paid` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/pay` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/pdf` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/ticket` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/customer-visits/view` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/stop-emails` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/stop-emails/view` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/stop-emails/{secret}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/stop-emails/{secret}` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `customer` (view, create, edit, delete, archive, configure); `customergroup` (view, create, edit, delete); `customerenquiry` (view, create, edit, delete); `customersegment` (view, create, edit, delete); `customercampaign` (view, create, edit, delete, publish)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapCollectionContacts`, `CapCustomerCredit`, `CapCustomerLookup`, `CapCustomerLoyaltyMirror`, `CapCustomerSegments`, `CapCustomerSignup`, `CapInvoiceContacts`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapCustomerPapers`, `CapCustomerPoints`, `CapCustomerTickets`, `CapFinanceDocuments`, `CapFinancePost`, `CapFinanceReceivables`, `CapQuotationDrafts`, `CapSalesReporting`, `CapUserLookup`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `customer_balance_split_log`, `customer_balance_split_review`, `customer_campaign_links`, `customer_campaign_people`, `customer_campaigns`, `customer_consents`, `customer_contacts`, `customer_enquiries`, `customer_groups`, `customer_interactions`, `customer_page_visits`, `customer_pages`, `customer_segment_members`, `customer_segments`, `customer_transactions`, `customers`
- **Personal Data (`PersonalData`) Tables**: `customer_balance_split_log`, `customer_balance_split_review`, `customer_campaign_people`, `customer_consents`, `customer_contacts`, `customer_enquiries`, `customer_interactions`, `customer_page_visits`, `customer_segment_members`, `customer_transactions`

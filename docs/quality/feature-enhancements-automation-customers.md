# Automation and customer feature checks

Comparison baseline `d8c81e6d`. Page routes and record actions come from the module manifests. The shared record-list tests mount each list with its own configuration and exercise its eligible actions. Each link identifies the implementation or test suite for that entry.

## Developer tools

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Developer tools](../../web/modules/automation/dev-tools/pages/DevToolsHubPage.tsx) `dev-tools/` | Search by tool name or purpose | Limit results to guides or utilities | Reopen a filtered search by URL | [DevToolsPages.test.tsx](../../web/modules/automation/dev-tools/pages/DevToolsPages.test.tsx) |
| [Cron builder](../../web/modules/automation/dev-tools/pages/CronPage.tsx) `dev-tools/cron` | Copy a single run as a UTC instant | Compare UTC alongside local schedule times | Identify startup-triggered schedules when no next date exists | [CronPanels.test.tsx](../../web/modules/automation/dev-tools/cron/CronPanels.test.tsx) |
| [Epoch time](../../web/modules/automation/dev-tools/pages/EpochPage.tsx) `dev-tools/epoch` | Edit the local time to millisecond precision | Share milliseconds without losing dates close to the Unix epoch | Jump to UTC midnight of the selected moment | [time-format.test.ts](../../web/modules/automation/dev-tools/epoch/time-format.test.ts) · [epoch-storage.test.ts](../../web/modules/automation/dev-tools/epoch/epoch-storage.test.ts) · [ConverterCard.test.tsx](../../web/modules/automation/dev-tools/epoch/ConverterCard.test.tsx) |
| [UUID forge](../../web/modules/automation/dev-tools/pages/UuidPage.tsx) `dev-tools/uuid` | Set an exact batch size | Find identifiers by a case-insensitive fragment | Copy just the matching identifiers | [UuidWorkspace.test.tsx](../../web/modules/automation/dev-tools/uuid/UuidWorkspace.test.tsx) |
| [UUID guide](../../web/modules/automation/dev-tools/pages/UuidGuidePage.tsx) `dev-tools/uuid/guide` | Compare sortable and deterministic versions | Search FAQ questions and answers | Copy individual format examples | [UuidGuide.test.tsx](../../web/modules/automation/dev-tools/uuid/UuidGuide.test.tsx) |

## Edge functions

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Functions studio](../../web/modules/automation/edge-functions/pages/EdgeFunctionsPage.tsx) `edge-functions/` | Format JSON locally before running | Restore the selected function’s previous payload | Clear obsolete results after editing payloads | [TestRunner.test.tsx](../../web/modules/automation/edge-functions/components/TestRunner.test.tsx) · [useTestRunner.test.ts](../../web/modules/automation/edge-functions/lib/useTestRunner.test.ts) |
| [Serverless functions](../../web/modules/automation/edge-functions/module.ts) `edge-functions/functions` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Workflows

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Workflows](../../web/modules/automation/workflow/pages/WorkflowListPage.tsx) `workflow/` | Filter by record trigger | Filter by workflow owner | Isolate pending reviews in a shareable view | [WorkflowListPage.test.tsx](../../web/modules/automation/workflow/pages/WorkflowListPage.test.tsx) |
| [Connections](../../web/modules/automation/workflow/pages/ConnectionsPage.tsx) `workflow/connections` | Find records with no connected workflow | Isolate records with approval coverage | Collapse all opened records and clear the URL selection | [ConnectionsPage.test.tsx](../../web/modules/automation/workflow/pages/ConnectionsPage.test.tsx) |
| [Runs](../../web/modules/automation/workflow/pages/RunsPage.tsx) `workflow/executions` | Find a run by its reference | Filter retries on the current page | Return to the previous page when an uncounted page empties | [RunsPage.test.tsx](../../web/modules/automation/workflow/pages/RunsPage.test.tsx) |
| [Workflow run](../../web/modules/automation/workflow/pages/RunDetailPage.tsx) `workflow/executions/:runId` | Filter steps by outcome | Jump to a particular attempt | Copy a direct link to an attempt | [RunDetailPage.test.tsx](../../web/modules/automation/workflow/pages/RunDetailPage.test.tsx) |
| [Templates](../../web/modules/automation/workflow/pages/TemplatesPage.tsx) `workflow/templates` | Find recently used templates | Filter by setup requirements | Compare two templates before installation | [TemplatesPage.test.tsx](../../web/modules/automation/workflow/pages/TemplatesPage.test.tsx) |
| [Business rules](../../web/modules/automation/workflow/pages/LogicCatalogPage.tsx) `workflow/logic` | Search rule tags or input/output fields | Combine application and approval filters | Clear previously displayed results on a permission refusal | [ruleStanding.test.ts](../../web/modules/automation/workflow/lib/ruleStanding.test.ts) · [LogicCatalogPage.test.tsx](../../web/modules/automation/workflow/pages/LogicCatalogPage.test.tsx) |
| [Changes to approve](../../web/modules/automation/workflow/pages/LogicChangesPage.tsx) `workflow/logic-changes` | Search by rule key, sender or change summary | Isolate personal or other people’s submissions | Prioritize the oldest submission | [LogicChangesPage.test.tsx](../../web/modules/automation/workflow/pages/LogicChangesPage.test.tsx) |
| [Business rule](../../web/modules/automation/workflow/pages/LogicStudioPage.tsx) `workflow/logic-studio` | Copy the rule key | Copy the simulator sample as JSON | Open the approvals queue filtered to the active rule | [LogicStudioPage.test.tsx](../../web/modules/automation/workflow/pages/LogicStudioPage.test.tsx) |
| [Workflow designer](../../web/modules/automation/workflow/pages/WorkflowDesignerPage.tsx) `workflow/canvas/:workflowId` | Find earlier revisions | Compare an older revision with the published version | Locate a waiting test step and refresh the run without restarting it | [WorkflowDesigner.publish.test.tsx](../../web/modules/automation/workflow/designer/WorkflowDesigner.publish.test.tsx) |
| [Approval chains](../../web/modules/automation/workflow/module.ts) `workflow/approval-chains` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Decision tables](../../web/modules/automation/workflow/module.ts) `workflow/decision-tables` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Saved templates](../../web/modules/automation/workflow/module.ts) `workflow/workflow-templates` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Installed templates](../../web/modules/automation/workflow/module.ts) `workflow/tenant-workflow-templates` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Bookings

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Calendar](../../web/modules/customers/bookings/pages/BookingsPage.tsx) `bookings/` | Jump directly to a date while keeping staff and week selection | Search calendar appointments | Isolate bookings awaiting confirmation through the URL | [BookingsPage.test.tsx](../../web/modules/customers/bookings/pages/BookingsPage.test.tsx) |
| [Online booking](../../web/modules/customers/bookings/pages/OnlineBookingPage.tsx) `bookings/online` | Filter booking services and staff | Copy opening hours to closed days | Open a QR code for the saved public booking page | [OnlineBookingPage.test.tsx](../../web/modules/customers/bookings/pages/OnlineBookingPage.test.tsx) |
| [Appointments](../../web/modules/customers/bookings/module.ts) `bookings/appointments` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `confirm` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `complete` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `bill` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `no-show` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `cancel` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Appointments / `cancel-ours` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Booking services](../../web/modules/customers/bookings/module.ts) `bookings/services` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Customers

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Overview](../../web/modules/customers/customers/pages/CustomersHubPage.tsx) `customers/` | Page through recently added customers | Search recent customers and reset to the first page | Identify customers without contact details | [CustomersHubPage.test.tsx](../../web/modules/customers/customers/pages/CustomersHubPage.test.tsx) |
| [Customer insights](../../web/modules/customers/customers/pages/CustomerInsightsPage.tsx) `customers/insights` | Rank repeat buyers by expected purchase date | Filter both lists by available contact method | Call or email directly from a matching row | [CustomerInsightsPage.test.tsx](../../web/modules/customers/customers/pages/CustomerInsightsPage.test.tsx) |
| [Enquiry](../../web/modules/customers/customers/pages/EnquiryPage.tsx) `customers/enquiry` | Reschedule an overdue follow-up | Reopen a closed enquiry | Check for duplicate customers before converting an enquiry | [EnquiryPage.test.tsx](../../web/modules/customers/customers/pages/EnquiryPage.test.tsx) · [ConvertEnquirySheet.test.tsx](../../web/modules/customers/customers/components/ConvertEnquirySheet.test.tsx) |
| [Email campaign](../../web/modules/customers/customers/pages/CampaignPage.tsx) `customers/campaign` | Open the delivery status list | Search delivery records | Refresh delivery details while polling or on demand | [CampaignPage.test.tsx](../../web/modules/customers/customers/pages/CampaignPage.test.tsx) |
| [New campaign](../../web/modules/customers/customers/pages/NewCampaignPage.tsx) `customers/campaign-new` | Preview eligible recipients by segment | Preview personalized sample text | Prevent duplicate submissions while saving | [NewCampaignPage.test.tsx](../../web/modules/customers/customers/pages/NewCampaignPage.test.tsx) |
| [Follow-ups](../../web/modules/customers/customers/pages/FollowUpsPage.tsx) `customers/follow-ups` | Find follow-ups in the loaded queue | Filter by due date | Combine date and contact-type filters | [FollowUpsPage.test.tsx](../../web/modules/customers/customers/pages/FollowUpsPage.test.tsx) |
| [Customer profile](../../web/modules/customers/customers/pages/CustomerProfilePage.tsx) `customers/profile` | Keep the selected tab across customers | Protect an unsaved interaction when switching customers | Search and progressively expand loaded activity | [CustomerProfilePage.test.tsx](../../web/modules/customers/customers/pages/CustomerProfilePage.test.tsx) |
| [Customer page](../../web/modules/customers/customers/pages/CustomerPortalPage.tsx) `customers/portal` | Search invoices by reference | Narrow by invoice status | Calculate totals for the matching invoices | [CustomerPortalPage.test.tsx](../../web/modules/customers/customers/pages/CustomerPortalPage.test.tsx) |
| [Customers](../../web/modules/customers/customers/module.ts) `customers/directory` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Enquiries](../../web/modules/customers/customers/module.ts) `customers/enquiries` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Enquiries / `won` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Enquiries / `lost` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Enquiries / `reopen` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Email campaigns](../../web/modules/customers/customers/module.ts) `customers/campaigns` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Interactions](../../web/modules/customers/customers/module.ts) `customers/interactions` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Account ledger](../../web/modules/customers/customers/module.ts) `customers/transactions` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Gift cards

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Cards](../../web/modules/customers/giftcards/pages/GiftCardsPage.tsx) `giftcards/` | Sort by issue date on the server | Filter funded or expiring cards on the current page | Show totals separately by currency | [GiftCardsPage.test.tsx](../../web/modules/customers/giftcards/pages/GiftCardsPage.test.tsx) |
| [Gift card ledger](../../web/modules/customers/giftcards/module.ts) `giftcards/ledger` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Loyalty

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Overview](../../web/modules/customers/loyalty/pages/LoyaltyHubPage.tsx) `loyalty/` | Retain fractional points in totals | Compare earning channels from the hub | See the previous and projected balance returned by a quote | [LoyaltyHubPage.test.tsx](../../web/modules/customers/loyalty/pages/LoyaltyHubPage.test.tsx) · [CustomerPoints.test.tsx](../../web/modules/customers/loyalty/components/CustomerPoints.test.tsx) · [PointsSimulatorSheet.test.tsx](../../web/modules/customers/loyalty/components/PointsSimulatorSheet.test.tsx) |
| [Loyalty accounts](../../web/modules/customers/loyalty/module.ts) `loyalty/accounts` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Points ledger](../../web/modules/customers/loyalty/module.ts) `loyalty/ledger` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Loyalty programs](../../web/modules/customers/loyalty/module.ts) `loyalty/programs` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Loyalty rewards](../../web/modules/customers/loyalty/module.ts) `loyalty/rewards` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Loyalty rewards / `redeem` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Loyalty rewards / `expire` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Loyalty rewards / `cancel` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Memberships

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Overview](../../web/modules/customers/memberships/pages/MembershipsHubPage.tsx) `memberships/` | Count members for tiers beyond the first page | Find a pending member by number | Filter the renewal queue by date | [MembershipsHubPage.test.tsx](../../web/modules/customers/memberships/pages/MembershipsHubPage.test.tsx) |
| [Members](../../web/modules/customers/memberships/module.ts) `memberships/members` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Members / `activate` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Members / `suspend` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Membership tiers](../../web/modules/customers/memberships/module.ts) `memberships/tiers` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Reservations

| Feature | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| [Floor plan](../../web/modules/customers/reservations/pages/FloorPage.tsx) `reservations/` | Find free tables that fit the party | Filter today’s reservations | Locate a waitlisted guest by name or phone | [FloorPage.test.tsx](../../web/modules/customers/reservations/pages/FloorPage.test.tsx) · [WaitlistPanel.test.tsx](../../web/modules/customers/reservations/components/WaitlistPanel.test.tsx) |
| [Reservations](../../web/modules/customers/reservations/module.ts) `reservations/bookings` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Reservations / `confirm` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Reservations / `seat` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Reservations / `no-show` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| Reservations / `cancel` | Find the eligible action by label or input | Preview its configured action | Copy a summary naming the active record | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |
| [Table layouts](../../web/modules/customers/reservations/module.ts) `reservations/tables` | Page with comma and period | Share the unsaved search text and layout | Restore a saved view while a search edit is pending | [ModuleEntityLists.test.tsx](../../web/apps/erp/components/ModuleEntityLists.test.tsx) |

## Linked workflows

| Workflow | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression tests |
|---|---|---|---|---|
| Enquiry conversion | Choose a duplicate explicitly when lookup fails | Start a quotation with the known customer | Block creation of an unnamed customer | [ConvertEnquirySheet.test.tsx](../../web/modules/customers/customers/components/ConvertEnquirySheet.test.tsx) |
| Single-card ledger | Search notes, dates and transaction sources | Filter by transaction type across the full ledger | Download a filtered statement | [CardLedger.test.tsx](../../web/modules/customers/giftcards/components/CardLedger.test.tsx) |
| Gift-card detail | Move between adjacent cards | Refresh the exact card in the open sheet | Copy its card number | [GiftCardsPage.test.tsx](../../web/modules/customers/giftcards/pages/GiftCardsPage.test.tsx) |
| Recognize expired balances | Reject a changed count, currency or total under row locks | Roll back earlier entries when a later posting fails | Return one receipt when two managers confirm the same batch | [reviewed_breakage_integration_test.go](../../backend/internal/modules/giftcards/repository/reviewed_breakage_integration_test.go) |
| Customer record / Points balance | Retain fractional balances and lifetime totals | Copy the current points summary | Refresh the balance from the customer record | [CustomerPoints.test.tsx](../../web/modules/customers/loyalty/components/CustomerPoints.test.tsx) |
| Customer record / Points history | Filter by local-day window | Filter by entry type before pagination | Download the matching page | [CustomerPoints.test.tsx](../../web/modules/customers/loyalty/components/CustomerPoints.test.tsx) |
| Customer record / Adjust points | Fill the available whole-point reversal | Preview the remaining fractional balance | Block reversal while a balance check is pending or has failed | [AdjustPointsSheet.test.tsx](../../web/modules/customers/loyalty/components/AdjustPointsSheet.test.tsx) |
| Customer record / Sell membership | Copy the quoted period and pre-tax amount | Prevent sale against a failed quote refresh | Offer renewal only to a caller who can edit that membership | [MembershipSaleSheet.test.tsx](../../web/modules/customers/memberships/components/MembershipSaleSheet.test.tsx) |
| Points simulator | Compare all earning channels | Use the quoted balance for the projection | Keep usable quotes when another channel fails | [PointsSimulatorSheet.test.tsx](../../web/modules/customers/loyalty/components/PointsSimulatorSheet.test.tsx) |
| Loyalty ledger | Filter account history by customer | Narrow by entry type before pagination | Filter on the local business day | [loyaltyApi.test.ts](../../web/modules/customers/loyalty/lib/loyaltyApi.test.ts) |
| Paid membership periods | Filter by period status | Search paid periods | Separate started-price totals by currency | [MemberPeriodsPanel.test.tsx](../../web/modules/customers/memberships/components/MemberPeriodsPanel.test.tsx) |
| Waitlist | Find guests by formatted phone number | Isolate parties that fit available tables | Prevent a repeated add while the request is pending | [WaitlistPanel.test.tsx](../../web/modules/customers/reservations/components/WaitlistPanel.test.tsx) |
| Workflow revision review | Search earlier versions | Compare with the published revision | Keep approval separate from restoration | [WorkflowDesigner.publish.test.tsx](../../web/modules/automation/workflow/designer/WorkflowDesigner.publish.test.tsx) |

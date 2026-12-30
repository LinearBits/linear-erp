# Sales and people feature checks

Comparison baseline: `d8c81e6d`. Each route below comes from the runtime module manifest. Numeric links locate a named regression case in the current checkout. Some cases verify multiple interactions.

The manifests expose 78 page entries, 69 entity lists and 98 named actions across 17 modules. Route aliases remain visible. List and action rows use the shared controls mounted by the [entity route](../../web/apps/erp/shell/ErpRoutes.tsx).

Each action named below supports finding an eligible action by its label or input, previewing it before execution, and copying the summary with record context. [Configured action review](../../web/apps/erp/components/RecordActionReview.tsx) · [every registered list and action](../../web/apps/erp/components/ModuleEntityLists.test.tsx) · [all 98 sales and people actions in allowed, refused and archived states](../../web/apps/erp/components/SalesPeopleActionEligibility.test.tsx) · [preview and duplicate-submit checks](../../web/apps/erp/components/useEntityTableSheetActions.test.tsx). These tests use fixtures and preserve the original posting and authorization paths.

| Entity list improvements | Implementation and regression cases |
|---|---|
| Copy the draft search and layout as a link; navigate pages with comma and period; restore a saved view over a pending search. | [EntityTablePage](../../web/apps/erp/components/EntityTablePage.tsx) · [3](../../web/apps/erp/components/EntityTablePage.test.tsx#L274), [1](../../web/apps/erp/components/EntityTablePage.test.tsx#L124), [2](../../web/apps/erp/components/EntityTablePage.test.tsx#L259) |

## b2b

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/b2b/pages/B2bHubPage.tsx) (module start) | Find renewals by customer or contract; isolate past-due renewals; exclude inactive tiers from the best discount. | [1](../../web/modules/sales/b2b/pages/B2bHubPage.test.tsx#L128), [2](../../web/modules/sales/b2b/pages/B2bHubPage.test.tsx#L144), [3](../../web/modules/sales/b2b/pages/B2bHubPage.test.tsx#L152) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [B2B contracts](../../web/modules/sales/b2b/module.ts) (`contracts`) | Share current view; page by keyboard; restore a saved view over pending search. | Activate, Terminate |
| [B2B tiers](../../web/modules/sales/b2b/module.ts) (`tiers`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## commissions

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/commissions/pages/CommissionsHubPage.tsx) (module start) | Search employee commissions; filter entries by status; withhold payouts until all approved entries have been read. | [1](../../web/modules/sales/commissions/pages/CommissionsHubPage.test.tsx#L170), [2](../../web/modules/sales/commissions/pages/CommissionsHubPage.test.tsx#L188) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Commission entries](../../web/modules/sales/commissions/module.ts) (`entries`) | Share current view; page by keyboard; restore a saved view over pending search. | Approve, Paid in cash, Paid by bank, Void |
| [Commission rules](../../web/modules/sales/commissions/module.ts) (`rules`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## pos

| Screen | Enhancements | Tests |
|---|---|---|
| [Sell](../../web/modules/sales/pos/pages/SellPage.tsx) (`sell`) | Locate a return by exact invoice; refill outstanding units; reconfirm card refunds after a tender or quantity change. | [1](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L117), [2](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L152), [3](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L198) |
| [Open tills](../../web/modules/sales/pos/pages/TillsPage.tsx) (`tills`) | Find a shift by cashier or register; rank visible shifts; show the actionable tills for the current employee. | [37](../../web/modules/sales/pos/pages/pages.test.tsx#L183), [38](../../web/modules/sales/pos/pages/pages.test.tsx#L212), [39](../../web/modules/sales/pos/pages/pages.test.tsx#L227) |
| [Live tills](../../web/modules/sales/pos/pages/LiveTillsPage.tsx) (`live`) | Find quiet terminals; rank shifts by sales; distinguish an unknown register state from a closed till. | [41](../../web/modules/sales/pos/pages/pages.test.tsx#L289), [42](../../web/modules/sales/pos/pages/pages.test.tsx#L310), [43](../../web/modules/sales/pos/pages/pages.test.tsx#L332) |
| [Till approvals](../../web/modules/sales/pos/pages/TillApprovalsPage.tsx) (`approvals`) | Find expiring approvals across pages; inspect discount depth; require a reason before rejecting cash out. | [45](../../web/modules/sales/pos/pages/pages.test.tsx#L464), [46](../../web/modules/sales/pos/pages/pages.test.tsx#L486), [47](../../web/modules/sales/pos/pages/pages.test.tsx#L522) |
| [Customer display](../../web/modules/sales/pos/pages/CustomerDisplayPage.tsx) (`customer-display`) | Find the register by number; clear interrupted carts on disconnect; keep the latest cart when an older session closes. | [18](../../web/modules/sales/pos/pages/CustomerScreenPage.test.tsx#L68), [19](../../web/modules/sales/pos/pages/CustomerScreenPage.test.tsx#L86), [51](../../web/modules/sales/pos/pages/pages.test.tsx#L803) |
| [Sales](../../web/modules/sales/pos/pages/SalesLedgerPage.tsx) (`sales`) | Filter takings by register; scope them to a cashier; reject invalid reporting windows before fetching sales. | [52](../../web/modules/sales/pos/pages/pages.test.tsx#L843), [53](../../web/modules/sales/pos/pages/pages.test.tsx#L879), [54](../../web/modules/sales/pos/pages/pages.test.tsx#L894) |
| [End of day](../../web/modules/sales/pos/pages/EndOfDayPage.tsx) (`end-of-day`) | Search closed sessions; step between company days; distinguish a counted zero from a missing count. | [56](../../web/modules/sales/pos/pages/pages.test.tsx#L1012), [9](../../web/modules/sales/pos/lib/endOfDay.test.ts#L4) |
| [Reconciliation history](../../web/modules/sales/pos/pages/ReconciliationPage.tsx) (`reconciliation`) | Find a historical close by session; drill into its register day; preserve the unknown count for older snapshots. | [57](../../web/modules/sales/pos/pages/pages.test.tsx#L1132), [13](../../web/modules/sales/pos/lib/reconciliation.test.ts#L18) |
| [Tips report](../../web/modules/sales/pos/pages/TipsReportPage.tsx) (`tips`) | Load a historical company window; filter by payment method and currency; drill into an employee’s tips. | [58](../../web/modules/sales/pos/pages/pages.test.tsx#L1222), [59](../../web/modules/sales/pos/pages/pages.test.tsx#L1244), [17](../../web/modules/sales/pos/lib/tipsReport.test.ts#L14) |
| [Receipt preview](../../web/modules/sales/pos/pages/ReceiptPreviewPage.tsx) (`receipt-preview`) | Select the active receipt design; compare both languages; prevent printing an unloaded or missing template. | [60](../../web/modules/sales/pos/pages/pages.test.tsx#L1307), [61](../../web/modules/sales/pos/pages/pages.test.tsx#L1338) |
| [Till staff](../../web/modules/sales/pos/pages/TillStaffPage.tsx) (`staff`) | Find explicit register assignments; isolate till-only accounts; order PIN-equipped staff by name. | [34](../../web/modules/sales/pos/pages/TillStaffPage.test.tsx#L122), [35](../../web/modules/sales/pos/pages/TillStaffPage.test.tsx#L139), [36](../../web/modules/sales/pos/pages/TillStaffPage.test.tsx#L147) |
| [Device pairing](../../web/modules/sales/pos/pages/DevicesPage.tsx) (`devices`) | Pair from a QR camera scan; import a pairing image; start another pairing for the selected register. | [29](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L186), [31](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L208), [32](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L221), [62](../../web/modules/sales/pos/pages/pages.test.tsx#L1376) |
| [Kitchen display](../../web/modules/sales/pos/pages/KdsPage.tsx) (`kds`) | Find late tickets by item; use stations discovered in the queue; confirm a cancellation. | [21](../../web/modules/sales/pos/pages/KdsPage.test.tsx#L64), [22](../../web/modules/sales/pos/pages/KdsPage.test.tsx#L104), [23](../../web/modules/sales/pos/pages/KdsPage.test.tsx#L128) |
| [Online ordering](../../web/modules/sales/pos/pages/OnlineOrderingPage.tsx) (`online-ordering`) | Copy opening hours to closed days; display a QR for the saved ordering page; retain edits made during a save. | [24](../../web/modules/sales/pos/pages/OnlineOrderingPage.test.tsx#L82), [25](../../web/modules/sales/pos/pages/OnlineOrderingPage.test.tsx#L101), [26](../../web/modules/sales/pos/pages/OnlineOrderingPage.test.tsx#L117) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Cashier sessions](../../web/modules/sales/pos/module.ts) (`sessions`) | Share current view; page by keyboard; restore a saved view over pending search. | Force close |
| [Cash movements](../../web/modules/sales/pos/module.ts) (`cash-movements`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Cashier ledger](../../web/modules/sales/pos/module.ts) (`cashier-ledger`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Parked orders](../../web/modules/sales/pos/module.ts) (`parked-orders`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Registers](../../web/modules/sales/pos/module.ts) (`registers`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Terminal profiles](../../web/modules/sales/pos/module.ts) (`terminal-configs`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Cash reasons](../../web/modules/sales/pos/module.ts) (`cash-reasons`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Modifier groups](../../web/modules/sales/pos/module.ts) (`modifier-groups`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Modifier options](../../web/modules/sales/pos/module.ts) (`modifier-options`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Receipt templates](../../web/modules/sales/pos/module.ts) (`receipt-templates`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Sale line items](../../web/modules/sales/pos/module.ts) (`sale-items`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Promotion claims](../../web/modules/sales/pos/module.ts) (`promotion-claims`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## price-tags

| Screen | Enhancements | Tests |
|---|---|---|
| [Dashboard](../../web/modules/sales/price-tags/pages/DashboardPage.tsx) (module start) | Look up an exact project ID; narrow projects by their label and product content; identify empty designs. | [10](../../web/modules/sales/price-tags/dashboard/dashboardData.test.ts#L201) |
| [Studio](../../web/modules/sales/price-tags/pages/EditorPage.tsx) (`editor`) | Limit commands to a section; find available commands; search keyboard shortcuts. | [1](../../web/modules/sales/price-tags/components/editor/editorRegions.test.tsx#L73) |
| [Templates](../../web/modules/sales/price-tags/pages/TemplatesPage.tsx) (`templates`) | Sort templates by default stock area; filter stock orientation; copy and restore the gallery view. | [3](../../web/modules/sales/price-tags/gallery/galleryInteractions.test.tsx#L97), [4](../../web/modules/sales/price-tags/gallery/galleryState.test.ts#L81) |
| [Labels](../../web/modules/sales/price-tags/pages/LabelsPage.tsx) (`labels`) | Sort templates by default stock area; filter stock orientation; copy and restore the gallery view. | [3](../../web/modules/sales/price-tags/gallery/galleryInteractions.test.tsx#L97), [4](../../web/modules/sales/price-tags/gallery/galleryState.test.ts#L81) |
| [Products](../../web/modules/sales/price-tags/pages/ProductsPage.tsx) (`products`) | Combine words across product fields; look up exact SKUs; find missing barcodes, SKUs or translations. | [11](../../web/modules/sales/price-tags/components/products/productList.test.ts#L57) |
| [Print & export](../../web/modules/sales/price-tags/pages/ExportPage.tsx) (`export`) | Fit the preview to the page width; jump directly to a numeric page; go to either end of long print runs. | [2](../../web/modules/sales/price-tags/components/sheet/SheetPreview.test.ts#L621) |

## promotions

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/promotions/pages/PromotionsHubPage.tsx) (module start) | Search latest offers by coupon; isolate low or exhausted usage; expand matching results while keeping filters. | [5](../../web/modules/sales/promotions/lib/promotionRules.test.ts#L221), [9](../../web/modules/sales/promotions/pages/PromotionsHubPage.test.tsx#L124), [10](../../web/modules/sales/promotions/pages/PromotionsHubPage.test.tsx#L159) |
| [Rules and targeting](../../web/modules/sales/promotions/pages/PromotionRulesPage.tsx) (`rules`) | Simulate multiple basket lines and coupons; preview capped free units; undo cleared targeting. | [1](../../web/modules/sales/promotions/components/PromotionSimulator.test.tsx#L27), [6](../../web/modules/sales/promotions/pages/PromotionRulesPage.test.tsx#L104), [7](../../web/modules/sales/promotions/pages/PromotionRulesPage.test.tsx#L125) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Promotions](../../web/modules/sales/promotions/module.ts) (`all`) | Share current view; page by keyboard; restore a saved view over pending search. | Launch, Pause, Resume, Expire, Cancel |

## returns

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/returns/pages/ReturnsHubPage.tsx) (module start) | Switch reporting currency; filter returns by payback method; search the loaded period before pagination. | [1](../../web/modules/sales/returns/components/LatestReturnsSection.test.tsx#L124), [4](../../web/modules/sales/returns/pages/ReturnsHubPage.test.tsx#L173), [5](../../web/modules/sales/returns/pages/ReturnsHubPage.test.tsx#L244) |
| [New RMA request](../../web/modules/sales/returns/pages/NewReturnRequestPage.tsx) (`new`) | Find tracked goods; fill only visible blank quantities; reveal invalid quantities hidden by search. | [6](../../web/modules/sales/returns/pages/requestPages.test.tsx#L188), [7](../../web/modules/sales/returns/pages/requestPages.test.tsx#L233), [2](../../web/modules/sales/returns/lib/returnRequest.test.ts#L52) |
| [RMA request](../../web/modules/sales/returns/pages/ReturnRequestPage.tsx) (`requests/:id`) | Inspect outstanding units; restore the original receipt after a correction; validate the actual four-decimal return limit. | [8](../../web/modules/sales/returns/pages/requestPages.test.tsx#L290), [2](../../web/modules/sales/returns/lib/returnRequest.test.ts#L52) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Return orders](../../web/modules/sales/returns/module.ts) (`refunds`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [RMA requests](../../web/modules/sales/returns/module.ts) (`rma-requests`) | Share current view; page by keyboard; restore a saved view over pending search. | Open request, Submit, Approve, Reject, Close without settling, Reopen |
| [RMA items](../../web/modules/sales/returns/module.ts) (`rma-items`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## sales

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/sales/pages/SalesOverviewPage.tsx) (module start) | Compare the prior period; separate selected-currency totals; drill into an aging bucket. | [1](../../web/modules/sales/sales/components/OverviewLists.test.tsx#L64), [4](../../web/modules/sales/sales/components/useOverviewLoads.test.ts#L59), [34](../../web/modules/sales/sales/pages/SalesOverviewPage.test.tsx#L130) |
| [Quotation](../../web/modules/sales/sales/pages/QuotationDocumentPage.tsx) (`quotation`) | Sort document lines; export only matching lines; preserve source line numbers and currency in exports. | [2](../../web/modules/sales/sales/components/SalesDocumentView.test.tsx#L265) |
| [Sales order](../../web/modules/sales/sales/pages/OrderDocumentPage.tsx) (`order`) | Sort document lines; export only matching lines; preserve source line numbers and currency in exports. | [2](../../web/modules/sales/sales/components/SalesDocumentView.test.tsx#L265) |
| [Delivery](../../web/modules/sales/sales/pages/DeliveryPage.tsx) (`delivery`) | Deep-link the paper type; copy the delivery number; refresh the pick-list bundle information and underlying document together. | [38](../../web/modules/sales/sales/components/DeliveryView.test.tsx#L96) |
| [Invoice](../../web/modules/sales/sales/pages/InvoiceDocumentPage.tsx) (`invoice`) | Sort document lines; export only matching lines; preserve source line numbers and currency in exports. | [2](../../web/modules/sales/sales/components/SalesDocumentView.test.tsx#L265) |
| [Credit note](../../web/modules/sales/sales/pages/CreditNoteDocumentPage.tsx) (`credit-note`) | Sort document lines; export only matching lines; preserve source line numbers and currency in exports. | [2](../../web/modules/sales/sales/components/SalesDocumentView.test.tsx#L265) |
| [Pipeline](../../web/modules/sales/sales/pages/PipelinePage.tsx) (`pipeline`) | Share a server-side search in the URL; page busy stages separately; isolate upcoming deadlines. | [27](../../web/modules/sales/sales/pages/PipelinePage.test.tsx#L74), [28](../../web/modules/sales/sales/pages/PipelinePage.test.tsx#L86), [29](../../web/modules/sales/sales/pages/PipelinePage.test.tsx#L115) |
| [Order promising](../../web/modules/sales/sales/pages/OrderPromisingPage.tsx) (`promising`) | Filter risky orders independently; open the constrained product from its order; check fractional shortages on a requested day. | [24](../../web/modules/sales/sales/pages/OrderPromisingPage.test.tsx#L147), [25](../../web/modules/sales/sales/pages/OrderPromisingPage.test.tsx#L169), [26](../../web/modules/sales/sales/pages/OrderPromisingPage.test.tsx#L184) |
| [New document](../../web/modules/sales/sales/pages/OrderComposerPage.tsx) (`compose`) | Duplicate a quoted line independently; restore a removed line; restore the quoted price after edits. | [21](../../web/modules/sales/sales/pages/OrderComposerPage.test.tsx#L225), [22](../../web/modules/sales/sales/pages/OrderComposerPage.test.tsx#L246), [23](../../web/modules/sales/sales/pages/OrderComposerPage.test.tsx#L270) |
| [Coupon usage](../../web/modules/sales/sales/pages/CouponUsagePage.tsx) (`coupon-usage`) | Search coupon codes; filter by usage limit; switch to a date-aligned discount trend. | [18](../../web/modules/sales/sales/pages/CouponUsagePage.test.tsx#L107), [19](../../web/modules/sales/sales/pages/CouponUsagePage.test.tsx#L119), [20](../../web/modules/sales/sales/pages/CouponUsagePage.test.tsx#L129) |
| [Groups and segments](../../web/modules/sales/sales/pages/AudiencesPage.tsx) (`audiences`) | Search across audience views; sort segments; isolate empty or troubled audiences. | [15](../../web/modules/sales/sales/pages/AudiencesPage.test.tsx#L80), [16](../../web/modules/sales/sales/pages/AudiencesPage.test.tsx#L93), [17](../../web/modules/sales/sales/pages/AudiencesPage.test.tsx#L100) |
| [Customer segment](../../web/modules/sales/sales/pages/SegmentPage.tsx) (`segment`) | Duplicate a rule independently; undo deletion in place; show the change from saved membership. | [35](../../web/modules/sales/sales/pages/SegmentPage.test.tsx#L102), [36](../../web/modules/sales/sales/pages/SegmentPage.test.tsx#L121), [37](../../web/modules/sales/sales/pages/SegmentPage.test.tsx#L132) |
| [Price list products](../../web/modules/sales/sales/pages/PriceListItemsPage.tsx) (`price-list`) | Copy prices to a variant; preview quantity breaks; restore a removed row with its edits. | [30](../../web/modules/sales/sales/pages/PriceListItemsPage.test.tsx#L99), [31](../../web/modules/sales/sales/pages/PriceListItemsPage.test.tsx#L122), [32](../../web/modules/sales/sales/pages/PriceListItemsPage.test.tsx#L134) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Quotations](../../web/modules/sales/sales/module.ts) (`quotations`) | Share current view; page by keyboard; restore a saved view over pending search. | Mark sent, Mark accepted, Mark rejected, Mark expired, Convert to order, Cancel |
| [Sales orders](../../web/modules/sales/sales/module.ts) (`orders`) | Share current view; page by keyboard; restore a saved view over pending search. | Confirm, Start processing, Create invoice, Cancel |
| [Deliveries](../../web/modules/sales/sales/module.ts) (`deliveries`) | Share current view; page by keyboard; restore a saved view over pending search. | Mark sent, Mark received, Cancel, Cancel delivery |
| [Invoices](../../web/modules/sales/sales/module.ts) (`invoices`) | Share current view; page by keyboard; restore a saved view over pending search. | Issue, Set cost center, Cancel |
| [Credit notes](../../web/modules/sales/sales/module.ts) (`credit-notes`) | Share current view; page by keyboard; restore a saved view over pending search. | Issue, Apply to invoice, Cancel |
| [Recurring invoices](../../web/modules/sales/sales/module.ts) (`recurring`) | Share current view; page by keyboard; restore a saved view over pending search. | Pause, Resume, End |
| [Price lists](../../web/modules/sales/sales/module.ts) (`price-lists`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Coupons](../../web/modules/sales/sales/module.ts) (`coupons`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Customer groups](../../web/modules/sales/sales/module.ts) (`customer-groups`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Customer segments](../../web/modules/sales/sales/module.ts) (`customer-segments`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## subscriptions

| Screen | Enhancements | Tests |
|---|---|---|
| [Overview](../../web/modules/sales/subscriptions/pages/SubscriptionsHubPage.tsx) (module start) | Scope renewal amounts by billing day; find past-due renewals without billing errors; open the last invoice with permission. | [1](../../web/modules/sales/subscriptions/pages/SubscriptionsHubPage.test.tsx#L101), [2](../../web/modules/sales/subscriptions/pages/SubscriptionsHubPage.test.tsx#L111), [3](../../web/modules/sales/subscriptions/pages/SubscriptionsHubPage.test.tsx#L124) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Customer subscriptions](../../web/modules/sales/subscriptions/module.ts) (`customers`) | Share current view; page by keyboard; restore a saved view over pending search. | Activate, Pause, Resume, Cancel |
| [Plans](../../web/modules/sales/subscriptions/module.ts) (`plans`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## tips

| Screen | Enhancements | Tests |
|---|---|---|
| [Pay out tips](../../web/modules/sales/tips/pages/TipPayoutPage.tsx) (module start) | Search employees with unpaid tips; order payout candidates; open the employee’s unpaid entries. | [1](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L176), [2](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L193), [3](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L201) |
| [Pay out tips](../../web/modules/sales/tips/pages/TipPayoutPage.tsx) (`payout`) | Search employees with unpaid tips; order payout candidates; open the employee’s unpaid entries. | [1](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L176), [2](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L193), [3](../../web/modules/sales/tips/pages/TipPayoutPage.test.tsx#L201) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Tip entries](../../web/modules/sales/tips/module.ts) (`entries`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## benefits

| Screen | Enhancements | Tests |
|---|---|---|
| [Benefits hub](../../web/modules/people/benefits/pages/BenefitsHubPage.tsx) (module start) | Find enrollments; filter tax treatment; project quarterly coverage costs. | [3](../../web/modules/people/benefits/pages/BenefitsHubPage.test.tsx#L154), [6](../../web/modules/people/benefits/pages/BenefitsHubPage.test.tsx#L231), [7](../../web/modules/people/benefits/pages/BenefitsHubPage.test.tsx#L249) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Benefit plans](../../web/modules/people/benefits/module.ts) (`plans`) | Share current view; page by keyboard; restore a saved view over pending search. | Activate, Retire |
| [Benefit enrollments](../../web/modules/people/benefits/module.ts) (`enrollments`) | Share current view; page by keyboard; restore a saved view over pending search. | End coverage |

## hr

| Screen | Enhancements | Tests |
|---|---|---|
| [People hub](../../web/modules/people/hr/pages/PeopleHubPage.tsx) (module start) | Search by name or job title; filter recent or upcoming hires; expand matches beyond the eight-row preview. | [34](../../web/modules/people/hr/pages/peoplePages.test.tsx#L168) |
| [Org chart](../../web/modules/people/hr/pages/OrgChartPage.tsx) (`org-chart`) | Focus a reporting branch; search beyond that branch; isolate unresolved managers. | [19](../../web/modules/people/hr/pages/peoplePages.test.tsx#L222), [20](../../web/modules/people/hr/pages/peoplePages.test.tsx#L237), [21](../../web/modules/people/hr/pages/peoplePages.test.tsx#L245) |
| [Leave calendar](../../web/modules/people/hr/pages/LeaveCalendarPage.tsx) (`leave-calendar`) | Jump to a date; narrow by employee and leave type; export visible leave days including holidays. | [10](../../web/modules/people/hr/pages/leavePages.test.tsx#L236), [12](../../web/modules/people/hr/pages/leavePages.test.tsx#L271), [13](../../web/modules/people/hr/pages/leavePages.test.tsx#L309) |
| [Onboarding](../../web/modules/people/hr/pages/OnboardingPage.tsx) (`onboarding`) | Filter hires by department; distinguish recent and future starts; prioritize the most open steps. | [24](../../web/modules/people/hr/pages/peoplePages.test.tsx#L351), [25](../../web/modules/people/hr/pages/peoplePages.test.tsx#L375), [26](../../web/modules/people/hr/pages/peoplePages.test.tsx#L392) |
| [Request leave](../../web/modules/people/hr/pages/RequestLeavePage.tsx) (`request-leave`) | Preview calendar days; show paid and unpaid time separately; keep self-service requests bound to the signed-in employee. | [16](../../web/modules/people/hr/pages/leavePages.test.tsx#L606), [17](../../web/modules/people/hr/pages/leavePages.test.tsx#L626), [9](../../web/modules/people/hr/pages/leavePages.test.tsx#L229) |
| [Me](../../web/modules/people/hr/pages/MePage.tsx) (`me`) | Copy an employee contact card; deep-link a section; print the selected personal view. | [35](../../web/modules/people/hr/pages/staffPages.test.tsx#L568) |
| [Leave approvals](../../web/modules/people/hr/pages/LeaveApprovalsPage.tsx) (`approvals`) | Filter by decision rights; find overdrawn balances; count distinct employees on overlapping leave. | [14](../../web/modules/people/hr/pages/leavePages.test.tsx#L404), [15](../../web/modules/people/hr/pages/leavePages.test.tsx#L425), [6](../../web/modules/people/hr/lib/leaveApprovals.test.ts#L76) |
| [Time clock](../../web/modules/people/hr/pages/AttendancePage.tsx) (`time-clock`) | Find attendance by employee; rank hours; isolate late arrivals and absences. | [27](../../web/modules/people/hr/pages/staffPages.test.tsx#L248), [28](../../web/modules/people/hr/pages/staffPages.test.tsx#L270), [29](../../web/modules/people/hr/pages/staffPages.test.tsx#L296) |
| [Teams](../../web/modules/people/hr/pages/TeamsPage.tsx) (`teams`) | Filter staffing; preserve ordering on layout changes; export verified headcounts. | [22](../../web/modules/people/hr/pages/peoplePages.test.tsx#L317), [23](../../web/modules/people/hr/pages/peoplePages.test.tsx#L330) |
| [Employee profile](../../web/modules/people/hr/pages/EmployeeProfilePage.tsx) (`profile`) | Keep context when switching staff; collapse reporting lines; filter clock records by status. | [30](../../web/modules/people/hr/pages/staffPages.test.tsx#L420), [32](../../web/modules/people/hr/pages/staffPages.test.tsx#L442), [33](../../web/modules/people/hr/pages/staffPages.test.tsx#L463) |
| [Coming up](../../web/modules/people/hr/pages/StaffDatesPage.tsx) (`expiring`) | Find expiring documents by words; filter by type and urgency; export the matching dates. | [1](../../web/modules/people/hr/components/documents/documents.test.tsx#L170), [2](../../web/modules/people/hr/components/documents/documents.test.tsx#L205), [3](../../web/modules/people/hr/components/documents/documents.test.tsx#L216) |
| [HR settings](../../web/modules/people/hr/pages/HrSettingsPage.tsx) (`settings`) | Review changed settings; undo individual edits; discard the remaining draft. | [36](../../web/modules/people/hr/pages/staffPages.test.tsx#L734) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Employees](../../web/modules/people/hr/module.ts) (`employees`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Departments](../../web/modules/people/hr/module.ts) (`departments`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Staff documents](../../web/modules/people/hr/module.ts) (`documents`) | Share current view; page by keyboard; restore a saved view over pending search. | Mark as checked, Send back |
| [Contracts](../../web/modules/people/hr/module.ts) (`contracts`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Leave requests](../../web/modules/people/hr/module.ts) (`leave-requests`) | Share current view; page by keyboard; restore a saved view over pending search. | Approve, Reject, Cancel leave |
| [Leave balances](../../web/modules/people/hr/module.ts) (`leave-balances`) | Share current view; page by keyboard; restore a saved view over pending search. | Credit +1 day, Deduct 1 day |
| [Balance adjustments](../../web/modules/people/hr/module.ts) (`leave-adjustments`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Time logs](../../web/modules/people/hr/module.ts) (`time-logs`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Leave types](../../web/modules/people/hr/module.ts) (`leave-types`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Attendance](../../web/modules/people/hr/module.ts) (`attendance`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Public holidays](../../web/modules/people/hr/module.ts) (`holidays`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## payroll

| Screen | Enhancements | Tests |
|---|---|---|
| [Run payroll](../../web/modules/people/payroll/pages/RunPayrollPage.tsx) (`run`) | Limit off-cycle runs to selected employees; reset selection when period changes; open the calculated run directly. | [2](../../web/modules/people/payroll/components/CalculateRunForm.test.tsx#L128), [3](../../web/modules/people/payroll/components/CalculateRunForm.test.tsx#L149), [35](../../web/modules/people/payroll/pages/RunPayrollPage.test.tsx#L219) |
| [Import pay items](../../web/modules/people/payroll/pages/ImportPayItemsPage.tsx) (`import-pay-items`) | Identify physical input rows; require duplicate review; export rejected rows with server errors. | [6](../../web/modules/people/payroll/lib/payItemImport.test.ts#L80), [22](../../web/modules/people/payroll/pages/ImportPayItemsPage.test.tsx#L98), [23](../../web/modules/people/payroll/pages/ImportPayItemsPage.test.tsx#L117) |
| [Correct paid hours](../../web/modules/people/payroll/pages/CorrectHoursPage.tsx) (`correct-hours`) | Accept hours and minutes; preview the adjustment; restore the timesheet hours. | [12](../../web/modules/people/payroll/pages/CorrectHoursPage.test.tsx#L49), [13](../../web/modules/people/payroll/pages/CorrectHoursPage.test.tsx#L69), [15](../../web/modules/people/payroll/pages/CorrectHoursPage.test.tsx#L97) |
| [Payroll register](../../web/modules/people/payroll/pages/PayrollRegisterPage.tsx) (`register`) | Search personal numbers locally; isolate missing filing numbers; sort dynamic pay components numerically. | [8](../../web/modules/people/payroll/lib/payrollRegister.test.ts#L176), [29](../../web/modules/people/payroll/pages/PayrollRegisterPage.test.tsx#L98), [30](../../web/modules/people/payroll/pages/PayrollRegisterPage.test.tsx#L124) |
| [Final settlement](../../web/modules/people/payroll/pages/FinalSettlementPage.tsx) (`final-settlement`) | Preview manual adjustments; duplicate a settlement line; restore a removed adjustment. | [17](../../web/modules/people/payroll/pages/FinalSettlementPage.test.tsx#L192), [18](../../web/modules/people/payroll/pages/FinalSettlementPage.test.tsx#L208), [20](../../web/modules/people/payroll/pages/FinalSettlementPage.test.tsx#L242) |
| [Year summary](../../web/modules/people/payroll/pages/YearSummaryPage.tsx) (`year-summary`) | Filter by employee ID; narrow by payslip count; compare the prior year on demand. | [37](../../web/modules/people/payroll/pages/YearSummaryPage.test.tsx#L106), [38](../../web/modules/people/payroll/pages/YearSummaryPage.test.tsx#L121) |
| [Liabilities due](../../web/modules/people/payroll/pages/LiabilityCalendarPage.tsx) (`liability-calendar`) | Align deep-linked months with their year; isolate months with open balances; find remittances by reference. | [24](../../web/modules/people/payroll/pages/LiabilityCalendarPage.test.tsx#L182), [25](../../web/modules/people/payroll/pages/LiabilityCalendarPage.test.tsx#L195), [26](../../web/modules/people/payroll/pages/LiabilityCalendarPage.test.tsx#L207) |
| [Payroll run](../../web/modules/people/payroll/pages/PayrollRunDetailPage.tsx) (`run-detail`) | Filter payslips by status; isolate net discrepancies; suppress bank exports on incomplete reads. | [1](../../web/modules/people/payroll/components/BankFileSection.test.tsx#L67), [31](../../web/modules/people/payroll/pages/PayrollRunDetailPage.test.tsx#L210), [32](../../web/modules/people/payroll/pages/PayrollRunDetailPage.test.tsx#L233) |
| [Payslip](../../web/modules/people/payroll/pages/PayslipPage.tsx) (`payslip`) | Review the net pay breakdown; switch to a printable full statement from summary view; block issue on a reconciliation mismatch. | [11](../../web/modules/people/payroll/lib/payslip.test.ts#L212), [33](../../web/modules/people/payroll/pages/PayslipPage.test.tsx#L202), [34](../../web/modules/people/payroll/pages/PayslipPage.test.tsx#L218) |
| [Advance or loan](../../web/modules/people/payroll/pages/LoanPage.tsx) (`loan`) | Filter entries by type; search by reference; reverse history order while retaining undo eligibility. | [27](../../web/modules/people/payroll/pages/LoanPage.test.tsx#L117), [28](../../web/modules/people/payroll/pages/LoanPage.test.tsx#L136) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Payroll runs](../../web/modules/people/payroll/module.ts) (`runs`) | Share current view; page by keyboard; restore a saved view over pending search. | Request approval, Approve, Change booking date, Pay employees, Reverse approval, Cancel run |
| [Payslips](../../web/modules/people/payroll/module.ts) (`payslips`) | Share current view; page by keyboard; restore a saved view over pending search. | Payment failed |
| [Salary payments](../../web/modules/people/payroll/module.ts) (`payments`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Pay items](../../web/modules/people/payroll/module.ts) (`pay-items`) | Share current view; page by keyboard; restore a saved view over pending search. | Approve, Cancel item |
| [Advances and loans](../../web/modules/people/payroll/module.ts) (`loans`) | Share current view; page by keyboard; restore a saved view over pending search. | Approve, Turn down, Cancel, Write off |
| [Final settlements](../../web/modules/people/payroll/module.ts) (`settlements`) | Share current view; page by keyboard; restore a saved view over pending search. | Approve, Discard, Cancel |
| [Salary components](../../web/modules/people/payroll/module.ts) (`salary-components`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Salary assignments](../../web/modules/people/payroll/module.ts) (`salary-assignments`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Tax brackets](../../web/modules/people/payroll/module.ts) (`tax-brackets`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Payroll liabilities](../../web/modules/people/payroll/module.ts) (`liabilities`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Remittances](../../web/modules/people/payroll/module.ts) (`remittances`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Days taken off pay](../../web/modules/people/payroll/module.ts) (`leave-days`) | Share current view; page by keyboard; restore a saved view over pending search. | — |
| [Paid days off](../../web/modules/people/payroll/module.ts) (`paid-days`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## performance

| Screen | Enhancements | Tests |
|---|---|---|
| [Performance hub](../../web/modules/people/performance/pages/PerformanceHubPage.tsx) (module start) | Search reviewer assignments; retain the actionable queue across views; select years outside the most recent four. | [1](../../web/modules/people/performance/components/ReviewCycle.test.tsx#L88), [2](../../web/modules/people/performance/pages/PerformanceHubPage.test.tsx#L177) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Goals](../../web/modules/people/performance/module.ts) (`goals`) | Share current view; page by keyboard; restore a saved view over pending search. | Activate, Mark completed, Cancel goal |
| [Reviews](../../web/modules/people/performance/module.ts) (`reviews`) | Share current view; page by keyboard; restore a saved view over pending search. | Submit, Approve, Send back, Acknowledge |

## recruitment

| Screen | Enhancements | Tests |
|---|---|---|
| [Recruitment hub](../../web/modules/people/recruitment/pages/RecruitmentHubPage.tsx) (module start) | Filter recent applications by stage; page upcoming interviews; distinguish missing headcounts from zero. | [16](../../web/modules/people/recruitment/pages/RecruitmentHubPage.test.tsx#L134), [17](../../web/modules/people/recruitment/pages/RecruitmentHubPage.test.tsx#L144), [18](../../web/modules/people/recruitment/pages/RecruitmentHubPage.test.tsx#L165) |
| [Pipeline](../../web/modules/people/recruitment/pages/PipelinePage.tsx) (`pipeline`) | Filter by application source; reorder candidates within a stage; copy a candidate email. | [13](../../web/modules/people/recruitment/pages/PipelinePage.test.tsx#L112), [14](../../web/modules/people/recruitment/pages/PipelinePage.test.tsx#L126), [15](../../web/modules/people/recruitment/pages/PipelinePage.test.tsx#L143) |
| [Interviews](../../web/modules/people/recruitment/pages/InterviewsPage.tsx) (`interviews`) | Search rooms in day and list views; isolate ended interviews awaiting recommendations; find usable guest links. | [10](../../web/modules/people/recruitment/pages/InterviewsPage.test.tsx#L117), [11](../../web/modules/people/recruitment/pages/InterviewsPage.test.tsx#L129), [12](../../web/modules/people/recruitment/pages/InterviewsPage.test.tsx#L146) |
| [Add applicant](../../web/modules/people/recruitment/pages/ApplicantIntakePage.tsx) (`intake`) | Find openings on later pages; use a suggested résumé URL; link to an existing application instead of duplicating it. | [3](../../web/modules/people/recruitment/pages/ApplicantIntakePage.test.tsx#L63), [4](../../web/modules/people/recruitment/pages/ApplicantIntakePage.test.tsx#L82), [5](../../web/modules/people/recruitment/pages/ApplicantIntakePage.test.tsx#L106) |
| [Interview room](../../web/modules/people/recruitment/pages/InterviewCanvasPage.tsx) (`interviews/:sessionId/canvas`) | Expand the code editor; save the snapshot by keyboard; restore saved notes after confirming. | [6](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L117), [7](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L135), [8](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L154) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Job openings](../../web/modules/people/recruitment/module.ts) (`openings`) | Share current view; page by keyboard; restore a saved view over pending search. | Open, Close |
| [Applications](../../web/modules/people/recruitment/module.ts) (`applications`) | Share current view; page by keyboard; restore a saved view over pending search. | Screen, Interview, Make offer, Reject, Reopen, Hire |

## scheduling

| Screen | Enhancements | Tests |
|---|---|---|
| [Week rota](../../web/modules/people/scheduling/pages/RotaPage.tsx) (module start) | Jump to a chosen week; narrow the grid by employee or role; export the filtered rota. | [7](../../web/modules/people/scheduling/pages/RotaPage.test.tsx#L140) |
| [Week rota](../../web/modules/people/scheduling/pages/RotaPage.tsx) (`rota`) | Jump to a chosen week; narrow the grid by employee or role; export the filtered rota. | [7](../../web/modules/people/scheduling/pages/RotaPage.test.tsx#L140) |
| [Roster check](../../web/modules/people/scheduling/pages/RosterCheckPage.tsx) (`check`) | Filter violations by employee and rule; restore schedule defaults; review eligible cover before assignment. | [2](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L262), [3](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L279), [4](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L289) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Shifts](../../web/modules/people/scheduling/module.ts) (`shifts`) | Share current view; page by keyboard; restore a saved view over pending search. | Cancel shift |
| [Schedules](../../web/modules/people/scheduling/module.ts) (`schedules`) | Share current view; page by keyboard; restore a saved view over pending search. | Publish, Cancel schedule |

## timesheets

| Screen | Enhancements | Tests |
|---|---|---|
| [Weekly grid](../../web/modules/people/timesheets/pages/WeeklyTimesheetPage.tsx) (`weekly`) | Navigate pay periods; fill blank workdays; keep the draft with its timesheet. | [5](../../web/modules/people/timesheets/pages/WeeklyTimesheetPage.test.tsx#L98) |
| [Approvals](../../web/modules/people/timesheets/pages/TimesheetApprovalsPage.tsx) (`approvals`) | Select weeks beyond the six shortcuts; filter by waiting time or hours; act on checked sheets only. | [1](../../web/modules/people/timesheets/pages/TimesheetApprovalsPage.test.tsx#L147), [2](../../web/modules/people/timesheets/pages/TimesheetApprovalsPage.test.tsx#L163), [3](../../web/modules/people/timesheets/pages/TimesheetApprovalsPage.test.tsx#L189) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Timesheets](../../web/modules/people/timesheets/module.ts) (`timesheets`) | Share current view; page by keyboard; restore a saved view over pending search. | Submit, Approve, Send back, Reopen |
| [Timesheet entries](../../web/modules/people/timesheets/module.ts) (`entries`) | Share current view; page by keyboard; restore a saved view over pending search. | — |

## training

| Screen | Enhancements | Tests |
|---|---|---|
| [Training hub](../../web/modules/people/training/pages/TrainingHubPage.tsx) (module start) | Find expired completions; filter follow-ups; export matching training assignments. | [1](../../web/modules/people/training/pages/TrainingHubPage.test.tsx#L119), [2](../../web/modules/people/training/pages/TrainingHubPage.test.tsx#L154) |

| Entity list | Shared list checks | Actions with find, preview and summary copy |
|---|---|---|
| [Courses](../../web/modules/people/training/module.ts) (`courses`) | Share current view; page by keyboard; restore a saved view over pending search. | Activate, Retire |
| [Enrollments](../../web/modules/people/training/module.ts) (`enrollments`) | Share current view; page by keyboard; restore a saved view over pending search. | Start, Mark completed, Cancel |

## Nested workflows checked separately

| Module | Workflow | Enhancements | Tests |
|---|---|---|---|
| pos | Refund a sale | Find an exact invoice; select just outstanding units; renew card confirmation after changing quantity or tender. | [1](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L117), [2](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L152), [3](../../web/modules/sales/pos/components/ReturnSheet.test.tsx#L198) |
| pos | Till order lookup | Search layaways on the server; repeat a prior search to refresh; distinguish paid layaways and late pickups. | [4](../../web/modules/sales/pos/components/TillOrders.test.tsx#L142), [5](../../web/modules/sales/pos/components/TillOrders.test.tsx#L171) |
| pos | Layaway settlement | Preview the remaining balance; preview the cancellation split; suppress cash posting when there is no enabled tender. | [6](../../web/modules/sales/pos/components/TillOrders.test.tsx#L390), [7](../../web/modules/sales/pos/components/TillOrders.test.tsx#L406) |
| pos | Pair a physical terminal | Confirm a validated camera scan; read a QR from an image locally; paste a spaced numeric pairing code. | [29](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L186), [31](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L208), [32](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L221), [33](../../web/modules/sales/pos/pages/PosTerminalPage.test.tsx#L245) |
| pos | Customer display connection | Clear an interrupted cart; reconnect without fetching customer details; retain a new cart when an older till closes late. | [18](../../web/modules/sales/pos/pages/CustomerScreenPage.test.tsx#L68), [19](../../web/modules/sales/pos/pages/CustomerScreenPage.test.tsx#L86), [20](../../web/modules/sales/pos/pages/CustomerScreenPage.test.tsx#L95) |
| pos | Approval decision | Show discount depth; block self-approval; require an explicit reason before turning down cash out. | [45](../../web/modules/sales/pos/pages/pages.test.tsx#L464), [46](../../web/modules/sales/pos/pages/pages.test.tsx#L486) |
| price-tags | Concurrent project editing | Open the merge flow after a concurrent write; block overwrite while downloading a newer document; preserve a closed project’s unsynced changes. | [6](../../web/modules/sales/price-tags/store/persistence.test.ts#L1543), [7](../../web/modules/sales/price-tags/store/persistence.test.ts#L1588), [9](../../web/modules/sales/price-tags/store/persistence.test.ts#L1659) |
| price-tags | Resolve duplicate project | Keep copied labels bound to their source product; roll back the temporary copy after replacement fails; keep a local copy beside a newer cloud version. | [5](../../web/modules/sales/price-tags/store/mergeDocs.test.ts#L66), [8](../../web/modules/sales/price-tags/store/persistence.test.ts#L1628), [9](../../web/modules/sales/price-tags/store/persistence.test.ts#L1659) |
| sales | Partial order invoicing | Review remaining lines; clear proposed quantities; preserve delivery precision for partial quantities. | [3](../../web/modules/sales/sales/components/SalesDocumentView.test.tsx#L405), [7](../../web/modules/sales/sales/lib/orderInvoicing.test.ts#L20) |
| sales | Quotation validity | Use the company calendar; flag past validity dates; restore the default validity date. | [23](../../web/modules/sales/sales/pages/OrderComposerPage.test.tsx#L270) |
| promotions | Promotion simulation | Evaluate separate cart lines; combine multiple coupon codes; explain policy exclusions. | [1](../../web/modules/sales/promotions/components/PromotionSimulator.test.tsx#L27), [2](../../web/modules/sales/promotions/components/PromotionSimulator.test.tsx#L80) |
| hr | Employee onboarding checklist | Find steps by words; isolate open steps; reject duplicate step titles on rename. | [4](../../web/modules/people/hr/components/onboarding/Checklist.test.tsx#L95), [5](../../web/modules/people/hr/components/onboarding/Checklist.test.tsx#L105) |
| payroll | Off-cycle payroll | Calculate selected employees only; reset final-pay selection when the pay period changes; stop an empty selection from turning into a company-wide calculation. | [2](../../web/modules/people/payroll/components/CalculateRunForm.test.tsx#L128), [3](../../web/modules/people/payroll/components/CalculateRunForm.test.tsx#L149) |
| recruitment | Interview room editing | Expand the code editor; save by keyboard; restore saved notes with explicit confirmation. | [6](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L117), [7](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L135), [8](../../web/modules/people/recruitment/pages/InterviewCanvasPage.test.tsx#L154) |
| scheduling | Shift cover | Filter to eligible employees; recheck ranking before assignment; reject a changed shift even when its assignee is unchanged. | [4](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L289), [5](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L302), [6](../../web/modules/people/scheduling/pages/RosterCheckPage.test.tsx#L316) |
| pos | Split cash payment | Fill half the outstanding balance in currency minor units; preview the share left for another tender; preview change due before posting. | [Cash split preview](../../web/modules/sales/pos/components/PaymentParts.test.tsx#L102) |

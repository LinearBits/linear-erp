# Linear ERP backend

The Go module `github.com/LinearBits/linear-erp`. The LinearBits host links it into its API when built with `-tags erp_embedded`. [Architecture](../docs/ARCHITECTURE.md) explains the design. [Development](../docs/DEVELOPMENT.md) covers setup and tests.

- [Layout](#layout)
- [Modules](#modules)
- [Commands](#commands)
- [Boundaries](#boundaries)
- [Checks](#checks)
- [API reference files](#api-reference-files)

## Layout

| Path | Purpose |
| --- | --- |
| `erp/` | The runtime the host opens: registration, session handling, workspaces, provisioning and the other calls the host makes |
| `internal/modules/` | The 56 domain modules, one directory each |
| `internal/suites/` | The suite catalog, table ownership and the packages that link each suite |
| `internal/platform/` | Shared services: plugin system, configuration, database pools, tenancy, jobs, HTTP middleware, storage and the composition root in `app/` |
| `internal/adapters/` | HTTP handlers, repositories, the event outbox and the seeder |
| `internal/domain/` | Domain event types |
| `internal/pkg/` | Small helpers that depend on nothing else in the ERP, such as money, dates and phone numbers |
| `internal/quality/` | Architecture and SQL boundary tests, with their baselines in `testdata/` |
| `internal/testutil/` | Fixtures and helpers for tests |
| `cmd/` | [Commands](#commands) |
| `db/seed/` | Seed manifests and data |
| `db/sqlc/` | Queries and schema inputs for [sqlc](https://sqlc.dev/), which generates `internal/adapters/repository/dbgen` |
| `docs/` | [API reference files](#api-reference-files) |
| `assets/fonts/` | Noto Sans and Noto Naskh Arabic fonts, embedded as a Go package; the PDFs of `internal/platform/documents` are drawn with them |
| `tools/gen-allimports/` | Regenerates the list that links every module |
| `load-tests/` | A [k6](https://k6.io/) smoke test for a standalone server |
| `scripts/` | Helper scripts for running a command in each module and for listing silent returns |

ERP database migrations live in `db/migrations/erp/` (composed with the host's core migrations in `../linear-bits/backend/db/migrations`).

Data from the add-ons is embedded in `internal/platform/localepack/egypt.json` and `internal/platform/industrypacks/packs.json`. Change the [add-on](../addons/README.md), not these files.

## Modules

Every module is a plugin with a manifest. The manifest names its permissions, entities, events and the capabilities it shares. The names and descriptions below come from those manifests.

Every installed module starts enabled for every workspace member. Roles still determine what each member can see and do. The policy is in [`shop_modules.go`](internal/platform/pluginkit/shop_modules.go):

| State in a new workspace | Modules |
| --- | --- |
| Always on | `customers`, `finance`, `hr`, `inventory`, `pos`, `purchasing`, `receiving`, `reports`, `returns`, `sales`, `tax`, `workflow` |
| Always on, as built-in services | `ai`, `apikeys`, `attachments`, `auth`, `billing`, `catalog`, `dashboard`, `edge_functions`, `export`, `invitations`, `observability`, `platformadmin`, `pos_session`, `system`, `templates`, `vendors`, `webhooks` |
| On by default, can be turned off | All other installed apps |

Workspace creation selects all optional apps for every industry. When a caller supplies `enabled_modules`, it selects exactly those optional apps. An empty list turns them all off. A company inherits the workspace selection until it saves its own override. Existing switches, suspended subscriptions and expired trials retain their states.

`TENANT_TOGGLEABLE_PLUGINS` controls which additional apps a workspace administrator may re-enable beyond the shop edition and the workspace plan. Platform administrators are exempt.

### Platform kernel

Schema `kernel`, 8 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`apikeys`](internal/modules/apikeys) | API Keys | API keys: issue, rotate and revoke. A key is given sets of records or single kinds to read or write, never more than its creator holds, with an optional budget of requests a minute. |
| [`attachments`](internal/modules/attachments) | Attachments | Private files kept with any business record, opened only by people who may open the record. A new or removed scan of a staff document ends a check that was opened before it. |
| [`auth`](internal/modules/auth) | Authentication & Authorization | User login, JWT sessions, MFA, OIDC/SSO, password management, roles and RBAC. A person can hold several roles in a company. A role can be held to some branches or to a person's own records, hide fields, and rule actions out. `auth/duties` keeps the permissions one person should not hold together (it warns, never blocks) and the reviews of who has access that an administrator signed off. |
| [`billing`](internal/modules/billing) | Billing | Platform plans (the apps they include and, when the operator sets them, how many people, companies and tills they cover), Stripe checkout and portal, invoices, payment methods and Stripe webhooks. |
| [`invitations`](internal/modules/invitations) | Invitations | Team member invitation issuance, acceptance and revocation. |
| [`observability`](internal/modules/observability) | Observability | Database performance and schema health endpoints for the platform observability UI. |
| [`platformadmin`](internal/modules/platformadmin) | Platform Admin | Cross-tenant operator functions: system health, background jobs, tenant counts, and deletion, restore and erasure holds of tenants. |
| [`system`](internal/modules/system) | System | Tenant provisioning and workspace settings, signup, audit logs, document locks, the tenant IP allowlist, the sign-in rules of a workspace (`internal/platform/tenant/erpsecurity`) and custom fields (`custom_field_definitions`: a company's own fields on customers, suppliers, products, employees, orders, bills and invoices, projects and assets). It also writes the notices people get in the app: approvals and leave decisions, late tickets, overdue invoices, bills and tasks, and low stock, each to those whose roles let them act on it, with a switch per kind. An approver who goes away names a stand-in for some days (`approval_stand_ins`): somebody who may already decide requests then decides the ones that wait for the approver, never their own or the approver's, and the decision names both. It also holds the copy, deletion and erasure of a whole workspace (`internal/platform/workspacedata`), and privacy requests of customers and former employees (`internal/platform/personaldata`). |

### Commerce and point of sale

Schema `commerce`, 10 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`b2b`](internal/modules/b2b) | B2B Wholesale | Wholesale contracts and price tiers for business customers. |
| [`catalog`](internal/modules/catalog) | Product Catalog | Products, variants, categories, brands, attributes, units of measure and barcode management. `setProductComponents` keeps what a product is made of (`product_components`): the parts of a bundle, which is sold as one priced line and keeps no stock, or of a product the shop makes ahead. A product comes in packs (a case of 12), each with its own barcode and price; `getItemUnits` lists the units a document line can be entered in. A product can carry its code in a public list (`item_code`, `item_code_list`: HS, CPV, UNSPSC or another; `platform/itemcode` checks its form), which electronic invoices state. |
| [`giftcards`](internal/modules/giftcards) | Gift Cards | Sell, top up and redeem gift cards, with a ledger of every balance change. The company's own rule (`promotions.gift_card.rules`) may stop a card from paying at checkout. |
| [`loyalty`](internal/modules/loyalty) | Loyalty Rewards | Loyalty programs: customers earn points on purchases and redeem them at the till. The company's own rules decide the points and the tier (`loyalty.calculate`) and who may redeem how much (`loyalty.validate_redemption`), for sales, invoices and rewards alike. A program can give new customers welcome points and keep a customer with points left from being archived. |
| [`pos`](internal/modules/pos) | Point of Sale | Cashier sessions, registers, cash management, shift totals by way to pay, terminal config, and table service: kitchen tickets with their order type, and each station's printer. Its `online` package is a restaurant's public ordering page and the orders the tills take from it. The company's rules decide on opening and closing a till (`pos.session.open`, `pos.session.close`), on the checkout (`pos.checkout.validate`) and on voids, changed prices and large discounts (`pos.overring.policy`). |
| [`pos_session`](internal/modules/pos_session) | POS Device & Cashier Sessions | Device pairing, cashier PIN/badge login, staff clock-in at the till, session tokens and tenant security for POS terminals. |
| [`promotions`](internal/modules/promotions) | Promotions Engine | Promotions that discount sales at the till. Which of them apply, how large they get and whether they stack is for the company's rules to say (`promotions.apply`, `promotions.stack_policy`). |
| [`returns`](internal/modules/returns) | Returns & Exchanges | Customer returns, exchanges and refunds against the original sale. A return request of the `rma` module that is settled for a till sale makes its return here. The company's rule (`pos.return.policy`) decides whether a till sale can still come back and the restocking fee. |
| [`rma`](internal/modules/rma) | RMA Management | Return authorization requests and the items they cover. A request can name the till sale or invoice it is for (`getRmaSource`, `createRmaFromDocument`, `linkRmaDocument`), which caps what can still come back. Once approved, `receiveRmaRequest` records what arrived by item, condition, serial number and batch, and where it goes: stock, scrap or the supplier. `settleRmaRequest` ends it in a refund, a credit note, store credit or a replacement order, less an optional restocking fee, through the return, credit note, payment and order services, then takes scrapped goods out with a stock adjustment; the request keeps the numbers of what it made and closes. Voiding what it made lets it be reopened (`reopenRmaRequest`) and settled again. The company's rule (`rma.eligibility_policy`) decides whether a request may be submitted, the fee and how it should end; its own version is asked again at approval and at settlement. |
| [`sales`](internal/modules/sales) | Sales | Sales orders, promotions, price lists, coupons, receipt templates, POS sales policies, the buyer's age check, order types and the service charge. A draft quotation and a pending order can be changed until they are sent or confirmed; an order names the warehouse it ships from, who sold it and its payment terms. A delivery (`sales_deliveries`) sends part or all of an order before or apart from its invoice: a pick list (which names the parts of a bundle, `getSalesDeliveryParts`), then a delivery note with its carrier and tracking number, and its goods leave stock once whichever document came first. A company can let an order wait for stock (`allow_backorders`, off by default). A quotation or an order can ask for a deposit, as a share of its total or an amount; an accepted quotation or an order not fully invoiced takes one (`takeOrderDeposit`), and an order that holds money is cancelled only after the money is refunded or kept. A till finds these documents by number, name or phone (`findTillOrders`) and takes their deposits. With layaway on (Settings, Sales; it ships off) a till sets goods aside for a customer: a sales order at the till's prices (`layaways` keeps its last day and terms) with a first payment, whose stock is held and not sold until it is paid in full and collected (`collectLayaway`), when its invoice books the sale. Cancelled, it pays everything back, or keeps the share the setting named when the goods were set aside, as income on the account chosen with it; the settings are how many days the customer has (30), the least first payment (20 percent), and the share kept (none). A till line for goods tracked by serial number or batch names the units it sells and, on a return, the units that come back; the receipt prints the serial numbers. A line for a bundle takes its parts from stock; the sale keeps what they were, for its void and its returns. Quotations, orders, invoices, credit notes and statements download as a PDF and are emailed with it; the copy of an invoice that was emailed is the one kept. When the company switches it on (Settings > Sales & CRM, off by default), a document has a link that opens it without an account (`/erp/shared`, `document_share_links`): the link expires, can be revoked and shows who opened it, emails carry it, an invoice says how to pay, and a quotation is accepted or declined there once. Invoices queued by other modules (`sales.invoice_emails`) are emailed by a job after they are committed, once each (`invoice_emails`). A recurring invoice (`recurring_invoices`) is made by an hourly job on each of its dates, issued or as a draft; `recurring_invoice_runs` keeps a date from being billed twice. Two settings that are off by default: `invoice_qr` prints a QR code (seller, tax number, time, total, tax) on invoices and credit notes, and `einvoice_attach` attaches Finance's electronic invoice to their emails. The company's rules decide the price (`pricing.resolve`), the lowest one (`pricing.min_price_guard`), who may give which discount (`sales.discount_approval`) and what may be sold on account (`sales.credit_check`), at the till and on every sales document alike. |

### Supply chain and inventory

Schema `supply`, 5 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`forecasting`](internal/modules/forecasting) | Demand Forecasting | Forecast models and the demand predictions they produce. The replenishment plan orders what the company's reorder rule says (`inventory.reorder.policy`). |
| [`inventory`](internal/modules/inventory) | Inventory | Warehouses, stock levels, movements, goods receipts and transactional stock updates. Every movement of a batch-tracked product also moves the batch in its warehouse (`batch_stock`), so a batch can be traced from its supplier to its customers and held back from sale. An invoice or credit note line for goods tracked by serial number or batch names the units it moves. When its stock was refused because nobody named them, `retryRefusedStockPosting` takes them from a person and keeps them on the document. What an order's delivery sent stays on Goods delivered, not invoiced until an invoice bills it (`delivered_goods_costs`). A document line for a bundle moves its parts, and the invoice keeps what they were for its credit notes. `getProductSupply` says how many of a bundle its parts are enough for. `makeItems` puts a stocked item together from the parts listed on it: the parts leave the warehouse and the item comes in at their cost, in one transaction kept in `stock_assemblies`; `undoMadeItems` takes it apart again while the units are still there. `listMakeableItems` and `previewMakeItems` say what the stock is enough for. A background job records what each company's stock was worth when its day ended (`stock_value_days`, `stock_value_positions`); `getStockValueAsOf` reads it back and compares it with the inventory accounts. A receipt takes a landed cost per bill, and `reverseLandedCost` takes one back out of stock and cost of sales. A stock count is kept on the server while people count (`startStockCount`, `saveStockCountLines`, `completeStockCount`, `reopenStockCount`): several of them on one sheet, on any device, with items found that the books do not expect, and tracked goods counted by naming serial numbers or batches. Every line is compared with the books as of the moment its shelf was counted, so sales during the count are no difference. `createStockCount` still records a finished count in one go. A count line can be counted in packs plus loose pieces. A warehouse can have its own reorder level, maximum and shelf for a product or variant (`product_warehouse_settings`, saved with `saveWarehouseLevels`), and is then low by itself. The company's rules decide which adjustments, write-offs, counted differences and transfer losses go through or wait for approval (`inventory.adjustment_policy`), and what counts as low and how much to order (`inventory.reorder.policy`). |
| [`purchasing`](internal/modules/purchasing) | Purchasing | Purchase orders, vendor quotations and procurement. An order line without a price takes the one on the supplier's list. A line ordered in packs keeps the pack's name, size and price; its `quantity` is always in the product's own unit. An order can name the warehouse it is delivered to. `getReorderPlan` lists what is low, first what another warehouse can spare and then what to buy, and `draftReorderOrders` drafts one order for each supplier and warehouse; the company setting `purchasing.auto_draft_purchase_orders` (off by default) does that every morning. A `PurchaseRequest` is what someone asks for; a buyer orders it with `orderPurchaseRequest` or declines it with `decidePurchaseRequest`. Orders download as a PDF. The company's rule (`purchasing.po_policy`) decides which orders need a request for quotation first and which are approved by themselves. |
| [`receiving`](internal/modules/receiving) | Receiving & Putaway | Goods receipts against purchase orders and putaway into warehouse stock, entered in pieces or in the packs they arrived in. A receipt that names no warehouse goes to the one its order names, then to the company's default for receiving. A delivery that is short or over is put to the company's rule (`receiving.variance_policy`). |
| [`vendors`](internal/modules/vendors) | Vendor Management | Vendor records (tax and registration numbers, address, how they charge tax, bank details behind the `vendorbank` permission), what they charge for each item, or each pack of it, by quantity and date (`VendorItem`, read with `getSupplierPrices`), and the contracts agreed with them. |

### Finance and accounting

Schema `finance`, 4 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`assets`](internal/modules/assets) | Fixed Assets | Fixed asset register with depreciation schedules posted to the ledger. An asset bought on credit is put in use by its supplier's bill. |
| [`budgeting`](internal/modules/budgeting) | Budget Planning | Budget lines per account and period, checked against actual spend. What happens to a purchase order, a bill or an expense past its budget is for the company's rule to say (`budgeting.overage_policy`). |
| [`finance`](internal/modules/finance) | Finance | Journal entries, including ones that repeat or reverse themselves, accounts receivable/payable, payments, transfers between own accounts, bank reconciliation (posted differences, card payouts, bank rules, signed-off statements), budgets, opening balances, tax returns with their filing, payment and refund, and tax deducted at source: from a supplier's payment, with a numbered certificate and a return of its own, or by a customer (`getPaymentWithholding`, `getWithholdingReport`; the company enters every rate). Late payers are written to from the collections worklist (`sendCollectionNotice`), once a day at each stage, or by an hourly job when the company turns that on in the `collections` settings (off by default, `platform/collectionsettings`); every email is a `collection_notices` row. A ledger line can carry a cost center (a branch, a department or a project): chosen by hand on a journal, bill, invoice or expense, else taken from the till, the warehouse or the department (`setCostCenterDefault`; one place, `service/cost_center.go`, resolves it for every module's posting through `plugincaps.CostSource`). A supplier bill line is booked to an expense category, an account, landed cost or a fixed asset, and can carry its own tax rate; an expense can name its supplier and the tax included. A supplier's credit against a bill (`createSupplierCreditNote`) is capped per line, carries the line's tax and is booked back where the line was; what it credits of a landed cost already added to stock under the bill's number is a purchase price difference. A deposit on a sales order or a quotation is a payment of type `customer_deposit`, owed to the customer on the store credit account until its own document uses it: applied to that document's invoices in order as they are issued, refunded (`deposit_refund`) or kept as income (`deposit_uses`). It is never spread over the customer's other invoices. Tax on a deposit is booked by the invoice, or when the deposit comes in once the company turns `tax_on_deposits` on (`platform/taxsettings`). Other modules hold and release deposits of their own through `finance.deposit_holding`. customer and a supplier can be marked as another company of the workspace (`setSisterCompany`, table `intercompany_partners`): an issued invoice or credit note is drafted there as a bill (`draftSisterBill`), linked to it, and issued by someone with a role there; a payment for the other company is booked in both in one transaction on the accounts due from and due to other companies, and taken back in both (`recordSisterPayment`, `voidSisterPayment`). Someone without a role in the other company sees that the link exists and nothing more. An issued invoice or credit note has an electronic form: a UBL 2.1 XML file (`makeEInvoice`, `getEInvoiceFile`, package `einvoice`), made only when the seller, the buyer, the lines and the tax have what it needs (`getEInvoice` lists what is missing) and kept in `einvoice_documents` with its state. An `einvoice.Provider` takes the finished file on; the only one there is keeps it for download and sends it nowhere. The rules of a country or a network are not checked. The company's rules decide when an invoice is due (`finance.payment_terms`), what a payment or a credit settles first (`finance.payment_allocation`), who may issue a credit note (`finance.credit_note_policy`) and what an expense has to meet (`finance.expense_policy`). |
| [`tax`](internal/modules/tax) | Tax Engine | Tax rates and zones that price tax on sales, purchases and the till. `tax_rate_history` keeps the rates a company charged before, so a sale a till made offline is booked at the rate of its time. The company's own rule (`tax.determine_rate`) decides the rate of a product category by place and channel; an exempt customer or product stays untaxed. |

### People and HR

Schema `people`, 10 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`benefits`](internal/modules/benefits) | Employee Benefits | Benefit plans and employee enrollments. |
| [`commissions`](internal/modules/commissions) | Sales Commissions | Commission rules and the commission entries they earn: a till sale for whoever sold it, and an invoice for its salesperson when it is issued or when it is paid in full, as the rule says (`earn_on`; blank leaves invoices out). An invoice made from a till sale, an opening invoice and an invoice without a salesperson earn nothing. A credit note or a return takes its share back, and a void or an invoice no longer paid takes back the rest: an entry not paid yet is voided, one that is paid is answered by a negative entry. Approval books the cost and what is owed (accounts 6050 and 2160). Approved entries are marked paid from cash or the bank, or, when HR settings say so (`commission_with_payroll`), by the payroll run that puts them on a payslip (`commissions.payroll`), never both. The company's rules decide what a sale earns (`commissions.calculate`) and how much of it a return, a credit note or a void takes back (`commissions.clawback_policy`). |
| [`hr`](internal/modules/hr) | HR | Human resources: employees, leave requests and attendance, clocked in the browser or at a paired till. Shifts fill the draft timesheet; one changed after its timesheet was sent or approved names that timesheet and is listed until the hours agree. Pay and job changes take effect on a chosen day and are kept with their history. Nobody changes their own pay, except the only owner of the business (`identity.GuardOwnPay`, also for salary components); somebody leaving works and signs in, at the till too, until their last working day, and an hourly job ends the employment after it. The job leaves a last day that passed over a week ago, with nobody marked as leaving, to a person; the profile says so. Each leave type says whether days left over are paid to a leaver (nothing by default), and HR settings hold the end-of-service steps, which ship empty: no figure of any country's law is built in. They also say from which day overtime of salaried staff, absence and lateness change pay; all of it ships off. Keeps each employee's documents and contracts with the day they run out, and reminds them and HR 60, 30 and 7 days before and on the day; permits, contracts, probation periods and training certificates count. Leave is put to the company's rule (`hr.leave.policy`) when it is sent, and to its own version again when it is approved. |
| [`payroll`](internal/modules/payroll) | Payroll | Payroll runs (regular, off-cycle and final pay), payslips, salary components with start and end dates, and one-off pay items: bonuses, penalties and corrections that a second person approves and one run pays. Hourly staff are paid approved timesheet hours and approved paid leave; public holidays are paid when the company turns that on. Hours wrong on a paid timesheet are corrected by a pay item. Overtime is hours over a day's or a week's limit, or work on a weekly day off or a public holiday, each hour counted once; salaried staff get it on top of the salary only from the day the company set, and one employee can be left out. From their own days, a salaried employee marked absent without approved leave loses the day and a late clock-in the minutes or a set part of the day; every day taken off is kept (`payroll_leave_days`), so it is taken once and given back when attendance is corrected or leave is approved. Pay that changes inside a period is paid by the day: each day at the pay of that day. A run's cost is booked in its own period; it is paid at once or in parts, each payment from its own cash or bank account, and a payment that comes back is owed again. Salary advances and staff loans are approved, paid out, and taken off pay in monthly instalments; what is owed stays on the receivable account 1150. A deduction or employer contribution owed by law carries a statutory code, and the payroll register of a month (`getPayrollRegister`) lists every employee with their tax and insurance numbers, a column per component and the total of each scheme, checked against the runs; it needs `employeecompensation:view` as well as the payroll right. A leaver's final settlement (`prepareFinalSettlement`, `approveFinalSettlement`) works out unused leave and end of service from those settings, adds typed pay, equipment not returned and deductions, is approved by a second person, and is paid as pay items by the final run; cancelling it before a run took it puts the leave back. When the company pays commission with payroll, a run first gathers what each of its employees was approved for and earned by the end of its period into one pay item (`books_to` `commission`), which comes off what is owed instead of adding to payroll cost; somebody who owes commission back waits until they earned more than that. |
| [`performance`](internal/modules/performance) | Performance Reviews | Employee goals and performance reviews. |
| [`recruitment`](internal/modules/recruitment) | Applicant Tracking | Job postings and the applications made to them. |
| [`scheduling`](internal/modules/scheduling) | Employee Scheduling | Employee shift rosters: draft a schedule of shifts, publish it to employees, cancel it. A limit in the company's own rule (`scheduling.roster_policy`) binds: a shift past it is not saved, and its schedule not published. |
| [`timesheets`](internal/modules/timesheets) | Time Tracking | Projects and the timesheets of hours logged against them. An approved timesheet can be reopened, with a reason, while payroll has paid nothing from it. The workflow rule `timesheets.overtime_policy` is checked when a timesheet is sent; its hours and rate decide pay only when HR settings say so. |
| [`tips`](internal/modules/tips) | Tip Management | Tips taken on sales and paid out to employees. The company's own rule (`tips.guard_policy`) decides which tips are taken and paid out, and which need a manager. |
| [`training`](internal/modules/training) | LMS & Training | Training courses and employee enrollments. |

### CRM and service operations

Schema `crm_ops`, 11 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`bookings`](internal/modules/bookings) | Appointment Bookings | Bookable services and the customer appointments made for them. The company's own cancellation rule (`bookings.cancellation_policy`) decides the fee and the part that goes back when an appointment is cancelled (`cancelBooking`, by the customer or by staff), and may refuse that it is cancelled, moved or archived; when it names `no_show` it decides about a missed appointment too, instead of the fee in Settings. A workflow cancels for the company with `cancelBooking` and for the customer, fee included, with `cancelBookingForCustomer`. `settleBookingCancellation` then raises the fee invoice, or gives money back on a credit note or a till return (`sales.booking_refunds`), or lets it go. Until a company writes its own rule nothing is asked. When the company switches it on, the customer is emailed once when an appointment is booked, moved or cancelled, and reminded before it (Settings > Bookings; off by default). A company can also open a public page (`/erp/book/<link>`, off by default) where visitors book a free time with the staff it chose; see [`online`](internal/modules/bookings/online). |
| [`collaboration`](internal/modules/collaboration) | Collaboration | Tasks, task templates and comments on any record, with mentions and pins. |
| [`customers`](internal/modules/customers) | Customers | Customer profiles, groups, segments and contact management. The contact log also holds what a late payer said and the day they promised to pay, and what each customer agreed to is kept with its date and source. A customer has people to speak to (`customer_contacts`); invoices, statements and payment reminders go to those marked for them, else to the customer's own address. Two cards of one customer are merged into one: each module declares the columns that name a customer (`pluginkit.CustomerRecords`) and `internal/platform/customermerge` moves them all in one transaction. `customer_enquiries` keeps people who asked and are not customers yet: `convertEnquiry` adds the customer and drafts a quotation (`sales.quotation_drafts`), `settleEnquiry` closes it as won or lost with a reason, and `listFollowUps` joins the next steps due with the follow-ups logged on contacts. A segment's rules (spend, purchases, last purchase, group, city, tags, own fields; `service/segment_rules.go`) decide who is in `customer_segment_members`: `setSegmentRules` and `refreshSegment` work it out at once, a job once a day, and promotions read it through `customers.segments`. `customer_campaigns` is one mail to the members who agreed to marketing: `startCampaign` lists them in `customer_campaign_people`, a job writes their mails in small batches through the company's own mail server, and the link in each mail stops the next one without a sign-in (`/public/stop-emails`). The message is written with a few marks (bold, italic, headings, lists, links) that [`mailmarkup`](internal/platform/mailmarkup) turns into HTML and text; no HTML of the author is ever sent. A campaign with `track_engagement` counts who opened the mail and who followed which link: the mail carries a one-dot image and its links go through this server (`/public/campaign-mail`), which finds the address in `customer_campaign_links` by the link's key and never takes it from the request. Each reader has a secret of their own for this, kept as a hash; test mails and the preview count nothing, and neither does anyone who stopped the mail. The [customer page](internal/modules/customers/customerpage) shows one customer their own invoices, orders, till purchases, points and support tickets without an account: they type the address on their card (or staff send it) and are emailed a link that works once and starts a visit of an hour (`customer_page_visits`, hashes only). The page is closed until an administrator opens it (`customer_pages`), and answers alike for an address that is on no card. |
| [`events`](internal/modules/events) | Event Management | Events and their sessions, from draft to published and completed. Cancelling an event cancels its open sessions and voids its unused tickets. |
| [`knowledge`](internal/modules/knowledge) | Knowledge Base | Knowledge base articles with review, version history and reading-list bookmarks. |
| [`memberships`](internal/modules/memberships) | Member Management | Membership tiers and the customers enrolled in them. A tier has a price and a period: selling or renewing a membership raises an invoice, and the end date moves once, when that invoice is issued. Voiding or fully crediting the invoice takes the days back. One that ended is renewed, not switched on again. Points can move a member up a tier (Settings > Memberships; off by default), and a membership tier rule the company publishes (`memberships.tier_policy`) decides the tier, the discount and how late a renewal may be, for every new member, renewal, sale, return and invoice; it moves members down too, never below a tier whose paid period runs. |
| [`reservations`](internal/modules/reservations) | Table Reservations | Table layouts and the reservations booked against them. The company's own seating rule (`reservations.seating_policy`) reads the party size, the weekday, the hour and the area, and decides how long a party keeps its table (`turn_minutes`, two hours without one) and the deposit asked per guest: `takeReservationDeposit` before the reservation is confirmed, then store credit for the bill when the party is seated, or `settleReservationDeposit` returns or keeps it (Settings > Bookings: hours before the visit). Sales books the money (`sales.visit_deposits`). When the company switches it on, the guest is emailed about a booking, a change, a cancellation and as a reminder (Settings > Bookings; off by default). |
| [`subscriptions`](internal/modules/subscriptions) | Subscription Billing | Subscription plans and the customers subscribed to them. A daily job issues the invoices of the periods that are due; they fall due by the subscription's payment terms, and are emailed to the customer when the subscription or the company's finance settings ask for it (off by default). An unpaid one turns overdue after the company's days of grace. The company's own rule (`subscriptions.dunning_policy`) is asked every day an invoice is late, and may email the customer, pause or cancel the subscription. |
| [`support`](internal/modules/support) | Customer Support | Customer support cases and a library of help articles. The assignee is told about a case given to them and about one that is late. The company's own rule (`support.sla_policy`, shared with tickets) sets by when a request is due from its priority, category, channel and customer; a change of these moves the times, and escalating tells the role the rule names. |
| [`ticketing`](internal/modules/ticketing) | Event Ticketing | Ticket types for events and the tickets issued against them. A ticket that is issued, voided or given back is announced to rules and workflows, whichever document did it. |
| [`tickets`](internal/modules/tickets) | Helpdesk Tickets | Helpdesk tickets and their comment threads. A reply is emailed to the customer once and shows whether it arrived; an internal note never leaves. The assignee is told about a ticket given to them and about one that is late. The due times follow the company's own `support.sla_policy`, as for support cases. |

### Analytics and reporting

Schema `analytics`, 3 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`dashboard`](internal/modules/dashboard) | Dashboard | KPI widgets, sales charts and top-product metrics for the home dashboard. |
| [`export`](internal/modules/export) | Data Import and Export | On-demand export of entity data to CSV or JSON, and imports from a file that the server checks, runs, continues and undoes. |
| [`reports`](internal/modules/reports) | Reports | Statements, aging, stock value, tax and transaction reports, and layouts, and the profit and loss by cost center (`getProfitLossByCostCenter`). `getConsolidatedStatements` puts the profit and loss and the trial balance of several companies side by side with their sum, for a caller who may read the statements of each (`plugincaps.CompanyActingPort`); what companies marked as each other's customer and supplier owe and sold each other is taken out as far as both say the same, and listed where they do not (`plugincaps.FinanceLookupPort.IntercompanyLedger`); profit on goods still in stock is not taken out. Also the schedules that email one to chosen addresses (Reports > Email schedules). A schedule shows what the person who saved it last may read, checked again at every run. |

### Automation and AI

Schema `automation`, 5 modules.

| Module | Name | What it owns |
| --- | --- | --- |
| [`ai`](internal/modules/ai) | AI Assistant | Assistant chat and text and image generation for other modules, metered per workspace. |
| [`edge_functions`](internal/modules/edge_functions) | Edge Functions | Run custom serverless JS functions in the platform. |
| [`templates`](internal/modules/templates) | Document Templates | Configurable document templates for invoices, receipts, purchase orders and other printable outputs. |
| [`webhooks`](internal/modules/webhooks) | Webhooks | Outbound webhook delivery for platform domain events to external HTTP endpoints. |
| [`workflow`](internal/modules/workflow) | Workflow Automation | Visual workflow canvas, logic engine, decision tables, a built-in node library and background scheduler. A rule can stand before any write of a record and any action of the ERP, and a workflow after it; [ARCHITECTURE.md](../docs/ARCHITECTURE.md) says what a module has to do for that. |

## Commands

Prepare the native library first with `make backend-native` from the repository root. Then run a command with `GOWORK=off go -C backend run ./cmd/<name>`.

| Command | What it does |
| --- | --- |
| `server` | Runs the ERP API on its own, on port `8081` by default. Deployments use the host instead. |
| `migrate` | Applies the host's migration tree, then arranges the suite schemas. `--dry-run` shows what would run. |
| `seed` | Loads seed data. `validate` and `validate-all` check the data without writing. |
| `create-admin` | Creates or updates the platform operator from `PLATFORM_USERNAME` and `PLATFORM_PASSWORD`. |
| `openapi` | `routes` writes the route list, `metadata` writes entity and function metadata. |
| `gen-entity-schemas` | Writes `docs/entity-schemas.json` from a migrated database. |
| `outbox-dlq` | Lists or replays domain events that could not be delivered: `--list`, `--replay <id>`, `--replay-all`. |
| `script-runner` | Runs one tenant script in its own process, so a script that uses too much memory cannot stop the API. |
| `rekey-secrets` | Seals stored secrets and till PINs under a new `APP_ENCRYPTION_KEY`. Counts only, until `--apply`. Runbook: the host's [key rotation](https://github.com/LinearBits/linear-bits/blob/main/docs/SECRETS_ENCRYPTION_KEY_ROTATION.md#erp-key). |
| `mcp` | A Model Context Protocol server for inspecting a local database. Read-only unless `MCP_ALLOW_WRITES=1`. |
| `healthcheck` | Calls `/healthz` on the local port. Used by container health checks. |
| `check-module-symmetry` | Compares each module with the layout expected of its tier in `internal/platform/symmetry/module_tiers.json`. |

These commands read the settings in [Configuration](../docs/CONFIGURATION.md).

## Boundaries

- Import only `github.com/LinearBits/linear-bits/shared/*` from the host, never its `internal/` packages.
- Never import one module from another. Use a capability from `internal/platform/plugincaps`, or [extend its records](../docs/DEVELOPMENT.md#extend-another-modules-records).
- Name suite tables without a schema, because their schema depends on configuration.
- Read other suites' data through their module's port, not with SQL.
- Lower the baselines in `internal/quality/testdata/`. Never raise them.

## Checks

Run these from the repository root.

```bash
make backend-native   # prepare the native library once
make backend-vet      # go vet ./...
make backend-arch     # architecture, hygiene and suite boundary tests
make backend-test     # go test -short ./...
```

Tests behind the `integration` tag need a [disposable PostgreSQL database](../docs/DEVELOPMENT.md#local-postgresql-tests): `make backend-database` migrates it and `make backend-test-database` runs them. CI runs them in both table layouts.

## API reference files

| File | Contents | How to update it |
| --- | --- | --- |
| `docs/swagger/swagger.json` | The OpenAPI description | Edit it. A test fails when a route is missing from it. |
| `docs/routes.json` | Every HTTP route | `go run ./cmd/openapi routes` |
| `docs/openapi-metadata.json` | Entities, their filter and sort fields, their suites, and function names | `go run ./cmd/openapi metadata` |
| `docs/entity-schemas.json` | Every entity's fields and types | `go run ./cmd/gen-entity-schemas`, against a migrated database |
| `docs/api/index.html` | The page that displays the OpenAPI description | Edit it |

Run the commands from `backend/` with `GOWORK=off`. The web app's list filters are built from `openapi-metadata.json`, so regenerate them together as described in [Generated files](../docs/DEVELOPMENT.md#generated-files).

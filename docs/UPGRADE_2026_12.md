# Upgrading to the December 2026 ERP release

This release adds 93 ERP migrations, and seven more for card payments, text messages, campaign counts, online order messages, prepaid return refund jobs (`erp.online_payment_refund_jobs`), and Web Push subscriptions (`erp.pos_push_subscriptions`), and changes how several parts of the ERP behave. Read this page before you deploy it to a server that already has workspaces.

## Before the deploy

1. **Back up the database** and check that the backup restores. For the hosted service, turn the recurring production backup back on and keep a copy outside the hosting project.
2. **List employees whose last working day just passed.** The first hourly run ends the employment, and closes the login, of anyone whose `termination_date` passed within the last seven days, even if nobody marked them as leaving. Clear or move the date for anyone who stays:

   ```sql
   SELECT tenant_id, company_id, id, termination_date
   FROM employees
   WHERE deleted_at IS NULL
     AND employment_status NOT IN ('terminated', 'resigned')
     AND termination_date BETWEEN current_date - 8 AND current_date;
   ```

   Run it as a role that can read every workspace; row security hides the rows from any other.

3. **Decide about two nightly jobs that never ran before.** The renewals of subscriptions (00:30 UTC) and the nightly depreciation (03:00 UTC) were built and never started, on any server. This release starts them, and a job that missed its time runs right after the server starts. The first run then:

   - bills every active subscription whose next billing date has come: one invoice for each period that was missed (24 at most), dated today, and emailed where the company or the subscription asks for that. Somebody who billed such a subscription by hand in the meantime bills it twice.
   - posts the depreciation of every month that is over and not posted yet, for every active schedule.

   These two queries show which companies that concerns. Run them as a role that can read every workspace:

   ```sql
   SELECT tenant_id, company_id, count(*) AS subscriptions, min(next_billing_date) AS oldest
   FROM erp.customer_subscriptions
   WHERE status = 'active' AND NOT COALESCE(archived, false) AND NOT COALESCE(voided, false)
     AND (next_billing_date IS NULL OR next_billing_date <= current_date)
   GROUP BY tenant_id, company_id;

   SELECT s.tenant_id, s.company_id, count(*) AS schedules,
     min(COALESCE(e.last_month, to_char(s.start_date, 'YYYY-MM'))) AS oldest
   FROM erp.depreciation_schedules s
   LEFT JOIN LATERAL (
     SELECT max(period_label) AS last_month FROM erp.depreciation_entries
     WHERE schedule_id = s.id AND status = 'posted'
   ) e ON true
   WHERE s.status = 'active' AND NOT COALESCE(s.archived, false)
     AND COALESCE(e.last_month, '') < to_char(current_date - interval '1 month', 'YYYY-MM')
   GROUP BY s.tenant_id, s.company_id;
   ```

   When they show anything, deploy with `JOBS_ON_HOLD=subscription-renewals,depreciation-run`. Correct the next billing dates with the companies, start each job with **Run now** on the platform console's Health tab, and then take the setting away.

4. **Pin the ERP commit** in `.github/workspace-revisions.json` of the host repository.

## The deploy

1. Apply the host's migrations first, then start the new backend. Keep the time between the two short: the old backend cannot accept an invitation to a second company once the roles migration has run, and it miscounts batch goods it receives in between.
2. Build the migrate binary with the `erp_embedded` tag, as the release image does.
3. The index for erasing workspaces blocks writes for a moment while it is built. Deploy outside opening hours.
4. Do not hand out second roles or branch limits until every server runs the new backend.
5. A development database that ran an earlier draft of these migrations needs `make db-resync-checksums`.

Each server opens one more database connection than before, to listen for changes. If uploads go to S3, its key also needs `s3:AbortMultipartUpload` on the files and `s3:ListBucketMultipartUploads` on the bucket.

## What people will notice

| Area | Change |
| --- | --- |
| Bank reconciliation | Statement and ledger lists each show up to 100 lines. Totals, search, suggestions and rules cover the period. Bulk actions apply to the visible page. **CSV** downloads all filtered rows and **Page CSV** downloads just the current page. A manual match keeps the ledger lines selected on other pages. |
| Apps | An app switched off for a company also stops its jobs and events |
| Email | A workspace can send 2,000 emails a day, and some sender names are reserved. Replying to a ticket now really sends an email |
| Sign-in | An allowed-network list also applies to live connections. Saving it makes everybody reconnect once |
| Assistants and site search | They follow the workspace's sign-in and network rules, so they find nothing in a workspace that limits its networks |
| Documents | Someone who may not see amounts can be refused a PDF they could open before |
| Approvals | A sole administrator may decide their own returns, expenses and timesheets, unless the workflow setting is off |
| Customer page | While it is open, changing a customer's email needs the right to see invoices, orders and sales |
| Till | The shift report has a new line for money that is not from sales. Only someone who may refund can pay back a table deposit |
| Busy records | Two changes to the same record at the same moment can be refused with 429. Trying again works |
| Shop installs | The nightly backup remembers its folder in `.backup-folder` |
| Lists | Every list has **Archived**. It shows archived records too, each with **Restore**. A list whose records are all archived says so, in place of "Create your first…" |
| Bookings | Marking a no-show bills the customer a fee once **Settings > Bookings > No-shows** holds a percentage. It starts at 0, which charges nothing |
| Bookings and tickets | A product tracked by serial number or batch is invoiced automatically, and staff can now pick specific serial numbers or batches on bookings and event ticket sales (`UnitPickFields`) |
| Email campaigns | A message can hold bold and italic text, headings, lists and links. Opens and clicks are counted unless the campaign turns that off |
| Course import and certifications | They follow the allowed-network list, like the rest of the ERP |
| Online orders | The guest is emailed when the order is received, accepted, ready or declined, if they left an address, and staff can inspect the sent-message log from the till sheet (addresses and numbers masked). A company with card payments can let guests pay on the page and opt in to background Web Push alerts |

Workspace erasure stays off until you set `WORKSPACE_ERASURE_ENABLED=true`. [Configuration](CONFIGURATION.md) explains that setting and how to replace the encryption key.

## Fixes that change what people see (December 27)

Tell shops about the first one before the deploy: it changes what customers are paid back.

**Returns and refunds**

- **The change-of-mind fee is now really kept.** The till sent a reason the store's rule did not know, so the fee under **Settings > Point of sale** was never charged. It is 15% after 14 free days unless the store set something else. The till shows goods, fee and refund before the money goes back, and only a manager can lower or waive the fee. To charge none, set it to 0 before the deploy.
- **Refund to card** on an invoice now needs open customer credit, so issue the credit note first. It uses that credit up. A refund the payment service did not answer shows **Finish refund** and is never paid twice. An amount that needs approval goes through **Refund credit** on the customer's page. A page left open during the deploy must be reloaded before it can refund.
- An online order's refund can be marked as given back by hand only when the card certainly did not get it.
- **Changing the payment key** (**Settings > Online payments**) closes payment pages that are still open. When the new key cannot be shown to belong to the same provider account, the signing secret is asked for again and online payment stays off until it is pasted.

**Payroll and people**

- Somebody taken back by the day after their last day keeps their hire date. After a real gap with unpaid earlier days, the save asks for their final pay first, or for a new hire date.
- A month spent wholly on unpaid leave pays no salary, and leave over New Year is checked against each year's balance.
- Somebody rehired in the same tax year is taxed on the whole year. Runs that are already final do not change.
- **Run payroll** says so before the run when a company has no income tax bands yet.

**Stock and purchasing**

- A variant without its own cost is averaged at its product's cost. Costs already stored wrong are not corrected: check them under **Inventory > Stock valuation**.
- An approved purchase order has **Receive goods** on its page.
- One product that cannot be ordered no longer stops the other suppliers' drafts, and the page names what was left out. Goods in transit are counted, so they are not bought twice.
- Product files are imported 100 rows at a time and may be of any length. Only the rows that failed stay on the page.

**Reports and dashboards**

- Tax returns and payment-method totals read every document of the period.
- Custom Sale widgets show net revenue and leave out voided and unfinished sales, so some figures go down.
- Undo leaves a record alone when somebody else changed it since.

**Access and apps**

- An app that is off for one company is off there for connected assistants, search and course imports too.
- Saving over a colleague's newer layout or script is refused and keeps what was typed.
- A link or button that would leave a form with unsaved edits asks first. The browser's own Back button does not.
- A manager can no longer switch a role back on that grants more than they may give.
- Platform operators confirm before they suspend a tenant or deactivate, reset or delete a user, and enter plan prices as normal amounts.

**Selling**

- A sale rung up offline is judged at the prices, promotions and coupons of that moment.
- Two people can no longer book the last table or the same appointment time.
- The kitchen screen's buttons read **Start prep**, **Mark ready**, **Mark served** and **Send back**.

**Before the new servers start, run the migrations.** They add `payslips.salary_paid_through`, `workflow_run_waits.sealed_outputs` and the refund job claims, and the new code needs all three.

## Online ordering for restaurants

A company with table service can open a public page where guests order for collection or delivery. It is off for every company until somebody who may configure the point of sale opens it under **Point of Sale > Online ordering**. It needs no new setting on the server.

1. Choose the menu, the opening hours and, for delivery, the product that is charged as the fee.
2. Save, then share the link. **New link** stops the old one at once.
3. At the till, **Online orders** counts the new ones. Accepting an order sends it to the kitchen and tells the guest when it is ready. **Take payment** puts it in the cart, and paying the sale finishes it.
4. To take card payment on the page, connect Stripe (see below), turn on **Let guests pay online orders on the page** under **Settings > Online payments**, and choose **How guests pay** on the ordering page: at the shop, online or at the shop, or online only. An order that must be paid online reaches the tills once it is paid, and is called off after 20 minutes without payment. A paid order shows **Paid online**, and **Complete the sale** rings it up without taking money again. Declining a paid order, or a guest cancelling one that is still new, sends the money back to the card; a refund that did not go through stays in the list as **Refund needed** with **Refund now**.

The LinearBits site must be deployed with this release too: it is what leaves its own header off `/erp/order/...`.

## Card payments, text messages and campaign counts

All three are off until a company sets them up. They use the company's own accounts, so the server needs no new setting. It does need `APP_BASE_URL` (the host sets it from its public address) and `APP_ENCRYPTION_KEY`, as before: without the first, no address for Stripe or Twilio is shown.

**Card payments (Settings > Online payments).** A company can connect either **Stripe** or **Revolut Business (Merchant API)** behind `platform/onlinepay.Provider`. For Stripe, paste a secret or restricted key (write access to Checkout Sessions, and to Refunds if guests pay online orders), add the endpoint address the page shows in Stripe (Developers > Webhooks) with these events, and paste the `whsec_` signing secret back:

- `checkout.session.completed`
- `checkout.session.async_payment_succeeded`
- `checkout.session.async_payment_failed`
- `checkout.session.expired`
- `charge.refunded`
- `charge.refund.updated`
- `refund.failed`

For Revolut, select **Revolut**, paste a Merchant API secret key (it starts with `sk_`) and, when the key does not say so itself, choose sandbox or live, add the webhook endpoint with `ORDER_COMPLETED`, `ORDER_AUTHORISED`, `ORDER_CANCELLED`, and `ORDER_FAILED`, and paste the `wsk_` signing secret back.

After that, an invoice opened from a shared link or from the customer's own page has **Pay now**. The customer pays on the provider's hosted page, and the payment is recorded against the invoice when confirmed. A payment that cannot be recorded (the invoice was paid or cancelled meanwhile, or the amount differs) is kept under **Payments to check** on the same settings page and on the invoice, never dropped. The money reaches the bank as a payout: match it under **Finance > Bank reconciliation > Card payout**.

**Text messages (Settings > Text messages).** The company connects its own Twilio account and sends itself a test text. To let customers stop the texts by answering STOP, it gives Twilio the address the page shows. Then it turns texts on for appointments and reservations under **Settings > Bookings**; texts about online orders have their own switch on the Text messages page. The company sets its own limit of texts a day (200 to start), and one number gets at most 10 a day.

**Campaign counts.** Each campaign mail carries a small image and rewritten links, so the report can show who opened and who clicked. Sent campaigns from before this release show no counts.

## Bank reconciliation pages

`getBankReconciliation` accepts `page_size` (default and maximum 100), independent zero-based `statement_offset` and `ledger_offset`, and optional `statement_filter`, `statement_search` and `ledger_search` fields. Use `page.filtered_statements` and `page.filtered_ledger` to request subsequent pages. The filters are `all`, `matched`, `unmatched`, `suggested` and `rules`. Suggestions can refer to entries in `candidate_lines` or the 500 most recent earlier open lines. For manual selection, `open_only: true` returns a paged list of open ledger lines including those earlier entries. Use the regular view for statement and balance totals.

Pairing reserves matching references across the period before comparing nearby dates. If a group of open entries with the same amount and overlapping date windows exceeds 50,000 lines or 8 MiB of matching text, the screen asks for a shorter period. It never displays a partial match as complete.

## Known limits

- **Refund credit** includes up to 10,000 open payments per customer or supplier, oldest first. Above that limit, the customer or supplier page explains why the refund cannot proceed. Apply payments to outstanding invoices or bills, then choose **Try again**.
- An online order paid on the page books its tax when the till rings it up, not when the card is charged. Stripe's processing fee is displayed on captured payment attempts (not auto-posted as a separate journal, to avoid double-booking against **Card payout**). Returns of prepaid online orders queue card refund jobs processed outside the database transaction and visible under **Settings > Online payments** with **Retry**. A refund that fails is tried again by itself for almost two days, then waits for **Retry**. Under **Returns**, one can be marked as given back by hand only when the card certainly did not get it, which also ends the card refund.
- A till that is offline cannot complete an order that was paid online.
- An offline sale or return that arrives after an approved stock count is now offset with a reconciliation adjustment so stock on hand matches the shelf count; tracked serial/batch items that already recorded unit differences raise a warning log for review.
- A layaway of an archived bundle can now be collected without restoring the bundle first.
- Stand-in approvers can now decide remote till approval requests on behalf of an absent approver (recording both users).
- Non-POS sales invoices and collected layaways now earn loyalty points when paid in full (and reverse pro rata on credit notes or voids).
- The online ordering page now supports Cloudflare Turnstile when configured, separates cancellation rate limits from order creation, adds a per-minute burst cap, and stops declined or cancelled orders from burning the restaurant's hourly live order quota.
- An ordering page takes 60 live orders an hour (25 unaccepted at once), and three open orders from one phone number. It does not offer products that are age-restricted, sold by weight, or tracked by serial number or batch.
- Card payments support **Stripe** and **Revolut Business (Merchant API)** behind `platform/onlinepay.Provider`. Staff can refund paid online invoices to the card directly from the invoice payment panel (in addition to online orders); external refunds made directly in the provider dashboard are still flagged for review.
- A no-show fee is billed at once only when the booking has a customer and is not paid yet. Otherwise it waits on the Bookings page.
- Text messages need the company's own Twilio account, and a paid one: a Twilio trial account can send only Twilio's own sample texts, so the test text is refused and nothing is saved until the account is upgraded. Background Web Push notifications for online orders use `WEB_PUSH_VAPID_PUBLIC_KEY` and `WEB_PUSH_VAPID_PRIVATE_KEY` when set, or derive a deterministic key pair from `APP_ENCRYPTION_KEY`, with service worker scope `/erp-push/`.
- Opens are an estimate: a mail program that blocks pictures counts none, and one that loads them ahead counts one that nobody read.
- An older invoice at a tax rate the country does not use is refused as an electronic invoice.
- Electronic invoices are made and checked here, but not sent to a tax authority. That needs an account with each authority.
- Screens are in English. Receipts, invoices and account names can print in Arabic.

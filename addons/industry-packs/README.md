<div align="center">

# Industry starter packs

**The apps each kind of business needs in the LinearBits ERP, with the receipt templates, business rules and workflows that get it trading.**

[![License: AGPL-3.0-or-later](https://img.shields.io/badge/license-AGPL--3.0--or--later-2563eb)](LICENSE)
[![Version 1.1.0](https://img.shields.io/badge/version-1.1.0-0f766e)](package.json)
![13 packs](https://img.shields.io/badge/packs-13-0ea5e9)
![33 bundles](https://img.shields.io/badge/bundles-33-f59e0b)

[What's inside](#whats-inside) · [Applying a pack](#applying-a-pack) · [Use it](#use-it) · [Run it locally](#run-it-locally) · [Not supported yet](#not-supported-yet) · [Contributing](../../CONTRIBUTING.md)

</div>

## Why these packs

A new company in the ERP starts with every optional app off and nothing set up. A shop owner should not have to know that a till needs the POS, inventory and sales apps, a receipt layout, and checkout rules before the first sale. A pack does that in one step, and says exactly what it did.

- **One pack per kind of business.** Each turns on its apps and creates its bundles.
- **Read it first.** `bundlePreview` says when each bundle acts, what it does and how it arrives, before anything is applied.
- **Safe to run again.** Applying a pack a second time creates only what is missing and reports the rest as already present.
- **Nothing goes live unreviewed.** Workflows arrive switched off and business rules arrive as drafts, for an administrator to check and turn on.

## What's inside

| Pack                                                  | For                               | Turns on                                                                                     | Creates                                                                                                                                                                                 |
| ----------------------------------------------------- | --------------------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Retail starter pack** (`pack.retail`)               | Retail                            | POS, inventory, sales, promotions, loyalty, returns                                          | Thermal receipt · Strict POS checkout · Permissive promotion stacking · Low stock: reorder or escalate · Low stock reorder policy triage · POS session cash check · Large refund review |
| **F&B / café starter pack** (`pack.fnb`)              | Fnb                               | POS, inventory, sales, promotions, tips                                                      | Thermal receipt · Strict POS checkout · Permissive promotion stacking · POS session cash check                                                                                          |
| **Wholesale starter pack** (`pack.wholesale`)         | Wholesale                         | POS, inventory, sales, purchasing, vendors, customers, B2B                                   | A4 receipt · Generous discount approval · Welcome new customers · VIP & business onboarding · Customer over the credit limit · Quotation follow-up · Goods received: record the bill    |
| **Online store starter pack** (`pack.ecommerce`)      | Ecommerce, online                 | catalog, inventory, sales, promotions, returns, return requests, tax, subscriptions, support | A4 receipt · Permissive promotion stacking · Online order fulfillment handoff · RMA eligibility triage · Low stock reorder policy triage · Payment failed dunning follow-up             |
| **Appointments & hospitality pack** (`pack.services`) | Services, hospitality, salon      | POS, sales, bookings, reservations, customers, loyalty, tips, support                        | Thermal receipt · Strict POS checkout · POS session cash check · Welcome new customers                                                                                                  |
| **Grocery and convenience pack** (`pack.grocery`)     | Grocery, convenience, supermarket | POS, inventory, sales, purchasing, vendors, promotions                                       | Compact receipt · Permissive promotion stacking · Low stock: reorder or escalate · Weekly stock review · Goods received: record the bill · POS session cash check                       |
| **Clothing and shoes pack** (`pack.fashion`)          | Fashion, clothing, shoes          | POS, inventory, sales, catalog, promotions, loyalty, returns                                 | Receipt with a returns note · Strict return policy · Permissive promotion stacking · Low stock: reorder or escalate · Large refund review · Loyalty tier upgrade · Price change check   |
| **Electronics shop pack** (`pack.electronics`)        | Electronics, phones, appliances   | POS, inventory, sales, catalog, returns, return requests, support                            | A4 proof of purchase · Strict return policy · RMA eligibility triage · High-value sale check · Price change check · Low stock: reorder or escalate                                      |
| **Pharmacy counter pack** (`pack.pharmacy`)           | Pharmacy, health                  | POS, inventory, sales, purchasing, vendors                                                   | Pharmacy receipt · Low stock: reorder or escalate · Weekly stock review · Goods received: record the bill · POS session cash check                                                      |
| **Restaurant pack** (`pack.restaurant`)               | Restaurant, bar, hospitality      | POS, inventory, sales, reservations, tips, HR, scheduling                                    | Café and restaurant receipt · POS session cash check · Weekly stock review · New hire onboarding                                                                                        |
| **Repair and workshop pack** (`pack.repair`)          | Repair, workshop, garage          | POS, inventory, sales, customers, finance, bookings, support                                 | A4 proof of purchase · Welcome new customers · Quotation follow-up · Overdue invoice follow-up · Low stock: reorder or escalate                                                         |
| **Office and consulting pack** (`pack.office`)        | Consulting, agency, office        | sales, customers, finance, timesheets                                                        | A4 receipt · Quotation follow-up · Overdue invoice follow-up · Customer over the credit limit · Large expense check                                                                     |
| **Team and payroll pack** (`pack.team`)               | Any business, staff               | HR, payroll, timesheets, scheduling                                                          | New hire onboarding · Leaver offboarding · Leave request triage · Payroll approved: release the payment                                                                                 |

Each bundle is one of three kinds the ERP creates:

| Kind               | Bundles                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | What applying it creates                                                                                                                          |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `receipt_template` | `doc.receipt.thermal`, `doc.receipt.a4`, `doc.receipt.compact`, `doc.receipt.counter`, `doc.receipt.exchange`, `doc.receipt.warranty`, `doc.receipt.pharmacy`                                                                                                                                                                                                                                                                                                                                                                                | A receipt template the till prints with. It becomes the company's default receipt when the company has none; otherwise its current default stays. |
| `logic`            | `logic.pos.checkout.validate`, `logic.promotions.stack`, `logic.sales.discount.approval`, `logic.pos.return.policy`                                                                                                                                                                                                                                                                                                                                                                                                                          | One of the ERP's built-in business rule templates, as a draft of the company's rule, to publish under Business rules.                             |
| `workflow`         | `wf.low.stock.reorder`, `wf.customer.onboarding`, `wf.pos.cash.check`, `wf.return.refund.review`, `wf.online.order.fulfillment`, `wf.rma.eligibility.triage`, `wf.low.stock.auto.po`, `wf.payment.failed.dunning`, `wf.vip.customer.onboarding`, `wf.weekly.stock.review`, `wf.goods.received.bill`, `wf.price.change.review`, `wf.high.value.sale`, `wf.quotation.follow.up`, `wf.overdue.invoice`, `wf.credit.limit.check`, `wf.expense.review`, `wf.loyalty.tier.up`, `wf.leave.review`, `wf.new.hire`, `wf.leaver`, `wf.payroll.release` | One of the ERP's built-in workflow templates, as a workflow that is switched off until someone turns it on.                                       |

## Applying a pack

The ERP reads this folder directly. `scripts/generators/build-erp-packs.mjs` writes the catalog to `backend/internal/platform/industrypacks/packs.json`, which is embedded in the ERP's Go build. The ERP serves the packs and applies them. The same data is packaged for npm as `@linearbits/industry-packs`.

```mermaid
flowchart LR
  A["src/packs.ts<br>src/bundles.ts"] --> B["build-erp-packs.mjs"]
  B --> C["embedded packs.json<br>in the ERP"]
  C --> D["Templates → Industry packs"]
  D -->|"apply"| E["apps turned on"]
  D -->|"apply"| F["receipt templates, draft rules,<br>switched-off workflows"]
```

A company administrator applies a pack to the company they are working in. The ERP turns on each app the pack names, then creates each bundle, and reports every app and bundle as one of:

- **applied**: turned on or created now;
- **already present**: it was already on, or the company already has it from an earlier apply;
- **skipped**, with the reason: for example an app the company's plan does not include, a bundle whose app is off, or a business rule the company already wrote itself (the pack never replaces it).

## Use it

```js
import { catalog } from '@linearbits/industry-packs';

const retail = catalog.packs.find((pack) => pack.id === 'pack.retail');
const bundles = retail.bundleIds.map((id) => catalog.bundles.find((bundle) => bundle.id === id));
```

To show what a pack adds before applying it:

```js
import { bundlePreview, packNextSteps } from '@linearbits/industry-packs';

bundlePreview('wf.expense.review'); // { when, does, arrives }, and receipt for a receipt template
packNextSteps(retail); // what is left to do by hand, in order
```

The same data is available as plain JSON at `@linearbits/industry-packs/packs.json`. The TypeScript types (`Catalog`, `Pack`, `Bundle` and one type per bundle kind) ship with the package.

## Run it locally

Use Node.js 24.19 or later and a sibling [LinearBits platform](https://github.com/LinearBits/linear-bits) checkout with its SDK built. Run these commands from the parent of both checkouts. The test script builds the npm package and preview first.

```bash
git clone https://github.com/LinearBits/linear-erp.git
cd linear-erp
npm install --prefix addons --no-save --package-lock=false --legacy-peer-deps typescript@5.9.3 qrcode@1.5.4 ../linear-bits/packages/sdk
npm --prefix addons/industry-packs test
cd addons/industry-packs
npm pack --dry-run
```

`npm test` builds `dist/` (the compiled module, its types and `dist/packs.json`) and runs the checks.

## Repository layout

| Path                      | What it holds                                                                                                                                                                            |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `src/packs.ts`            | The packs: the apps each turns on and the bundles it creates.                                                                                                                            |
| `src/bundles.ts`          | The bundles every pack draws on.                                                                                                                                                         |
| `src/preview.ts`          | What each bundle does, in plain words.                                                                                                                                                   |
| `src/types.ts`            | The types of the catalog.                                                                                                                                                                |
| `src/index.ts`            | The catalog, as `catalog`.                                                                                                                                                               |
| `scripts/build-packs.mjs` | Writes `dist/packs.json`.                                                                                                                                                                |
| `scripts/build-pages.mjs` | Builds the static catalog preview in `preview/index.html`.                                                                                                                               |
| `test/`                   | The catalog's rules, the ERP apps, templates and receipt fields they are checked against, and the reviewed catalog `dist/packs.json` must match (`test/fixtures/catalog-snapshot.json`). |

## Quality checks

`npm test` fails when any of these break:

- Pack and bundle ids are unique, and every bundle belongs to a pack.
- Every pack names its industries, apps the ERP has, and bundles that exist.
- Every bundle is a kind the ERP creates: a receipt template with a paper and type size the ERP accepts, a built-in workflow template, or a built-in business rule template for the rule it names.
- A pack turns on the app each of its bundles works for, as the ERP decides it.
- Every bundle has a preview, and a receipt preview follows its template.
- `dist/packs.json` carries the package version and matches the reviewed catalog in `test/fixtures/catalog-snapshot.json`, the packs and bundles the ERP embeds, so any change to them shows in review.

## Not supported yet

The packs' first outline named these bundles. The ERP cannot create them today, so the packs leave them out:

- **POS profiles** (`pos.profile.retail.quick`, `pos.profile.fnb.cafe`, `pos.profile.wholesale.counter`). The ERP has no POS profile record: till behaviour comes from the company's POS settings and from each register's terminal configuration, which belongs to a register and an employee.
- **Invoice and quotation layouts** (`doc.invoice.standard`, `doc.quotation.standard`). The ERP's standard layout already prints every invoice and quotation that has no template, so there is nothing to create.
- **Delivery note layout** (`doc.delivery.note`). The ERP prints every delivery of a sales order in its standard layout and keeps no template for it, so there is nothing to create.
- **Invoice-paid alert and order approval workflows** (`wf.invoice.paid.alert`, `wf.order.approval`). The ERP has no built-in workflow template for either, and a pack installs only built-in ones.
- **Form configurations** (`form.invoice.sales`, `form.sales.order`, `form.quotation`). The ERP has no form configuration record.
- **Layouts** (`layout.ar.clerk`). The ERP has no screen layout record.
- **Role presets** (`cashier`, `sales`). Roles are built into the ERP; a pack has none to create.

## Contributing

Read the [contribution guide](../../CONTRIBUTING.md) and use the [Add-on data error form](https://github.com/LinearBits/linear-erp/issues/new?template=addon_data_error.yml) to identify the affected pack or bundle. Follow the [Code of Conduct](../../CODE_OF_CONDUCT.md) and [report security issues privately](../../SECURITY.md).

## License

The npm archive includes the TypeScript source and a standalone compiler configuration. To rebuild an extracted package with TypeScript 5.9.3 and the SDK installed, copy `dist/tsconfig.source.json` to `tsconfig.json` in the package root, then run `npm run build`. Keep `LICENSE.txt` and `NOTICE.txt` alongside the generated preview pages.

Copyright © 2026 Ahmed Abdelmaaboud / LinearBits. This add-on uses the [GNU Affero General Public License v3.0 or later](LICENSE). See [NOTICE](NOTICE) for attribution.

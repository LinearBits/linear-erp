# ![Linear ERP](docs/showcase/cover.svg)

**A modular business suite for selling, stock, finance and people, built into the LinearBits platform.** Follow a sale from the till to the ledger, and turn on only the modules a business needs.

[**Browse the feature catalog**](https://linearbits.com/erp/features) · [Quick start](#quick-start) · [Modules](#modules) · [Architecture](docs/ARCHITECTURE.md) · [Documentation](#documentation) · [First contribution](#first-contribution)

[![License: BUSL-1.1](https://img.shields.io/badge/license-BUSL--1.1-2563eb)](LICENSE)
![Go 1.26.11](https://img.shields.io/badge/go-1.26.11-0f766e)
![Node.js 24.19.0](https://img.shields.io/badge/node-24.19.0-0f766e)
![Python 3.12](https://img.shields.io/badge/python-3.12-0f766e)

<a href="https://linearbits.com/erp/features">
  <picture>
    <source media="(max-width: 600px)" srcset="docs/showcase/narrow.png">
    <img src="docs/showcase/features.png" alt="Linear ERP feature catalog with filters for sales, operations, finance, people, service and platform features" width="100%">
  </picture>
</a>

A small business often runs its till, stock list, books and staff schedule in separate tools that disagree with each other. Linear ERP keeps them in one database, so a completed sale updates stock and posts to the ledger without retyping. A sale on account also updates the customer's balance.

This repository holds the ERP's Go backend, React screens, data add-ons and machine learning service. It does not run alone: the [LinearBits platform](https://github.com/LinearBits/linear-bits) provides the server, sign-in, database migrations and web build. The feature catalog is public. Company workspaces require sign-in.

## Features

- <img src="docs/showcase/store.svg" width="22" height="22" alt=""> **Run a checkout.** Open a [till](web/modules/sales/pos), take split payments in cash, by card, wallet, bank transfer or cheque, or on account, apply [promotions](web/modules/sales/promotions), redeem [gift cards](web/modules/customers/giftcards) and [loyalty points](web/modules/customers/loyalty), and handle [returns](web/modules/sales/returns). The till keeps selling when the server cannot be reached, then sends those sales when it reconnects.
- <img src="docs/showcase/box.svg" width="22" height="22" alt=""> **Keep stock moving.** Connect the [catalog](web/modules/operations/catalog), [purchase orders](web/modules/finance/purchasing), [warehouses](web/modules/operations/inventory) and [replenishment planning](web/modules/finance/budgeting).
- <img src="docs/showcase/chart.svg" width="22" height="22" alt=""> **Review the numbers.** Work with [journals, statements and bank reconciliation](web/modules/finance/finance), [tax](web/modules/finance/tax), [fixed assets](web/modules/finance/assets) and [reports](web/modules/overview/reports).
- <img src="docs/showcase/people.svg" width="22" height="22" alt=""> **Plan the team.** Connect [recruitment](web/modules/people/recruitment), [shifts](web/modules/people/scheduling), [timesheets](web/modules/people/timesheets), [payroll](web/modules/people/payroll) and [reviews](web/modules/people/performance).
- **Automate the routine.** Build [workflows](web/modules/automation/workflow) that start from ERP events, schedules or webhooks, and set business rules without changing code.
- **Print what the shop needs.** Design price tags, shelf labels and signs in [PriceTag Studio](web/modules/sales/price-tags), starting from the [label templates](addons/label-templates/README.md).
- **Start from a pack.** Apply a [retail, café or wholesale pack](addons/industry-packs/README.md), or the [Egypt chart of accounts, VAT and payroll bands](addons/locale-egypt/README.md).
- **Keep workspaces apart.** Membership and role checks guard each workspace, and PostgreSQL [row-level security](docs/ARCHITECTURE.md#tenancy-and-row-level-security) limits its queries to its own rows. That second layer needs the right [database role](docs/CONFIGURATION.md#database).
- **Forecast demand.** An optional [Python service](ml/services/erp/README.md) offers 34 prediction tasks, 13 of them validated against the ERP's tables.

<a href="docs/showcase/workflow.svg">
  <picture>
    <source media="(max-width: 600px)" srcset="docs/showcase/steps.svg">
    <img src="docs/showcase/workflow.svg" alt="Take an order → Check stock → Review sales" width="100%">
  </picture>
</a>

<details>
<summary><strong>See the product guide</strong></summary>

The [product guide](https://linearbits.com/erp/product) groups the modules by the work they support.

![The product guide groups the modules by the work they support.](docs/showcase/product.png)

</details>

## Quick start

<a id="local-verification"></a>

You need Go 1.26.11 or later, Node.js 24.19.0, Python 3.11 or later as `python3`, `make`, a C compiler, Git, OpenSSL, `curl`, `lsof` and Docker with Compose v2. The first run downloads packages and compiler tools, and clones two course repositories beside these.

Clone the repositories side by side. Keep these directory names, because the Go modules and web aliases use relative paths. The host needs the [Jobs](https://github.com/LinearBits/linear-job) suite beside the ERP to build both.

```bash
git clone https://github.com/LinearBits/linear-bits.git
git clone https://github.com/LinearBits/linear-erp.git
git clone https://github.com/LinearBits/linear-job.git
cd linear-erp
```

Start the platform with the ERP linked. This builds the API, starts a PostgreSQL 18 container, and migrates and seeds the database:

```bash
make -C ../linear-bits community-dev
```

Then:

1. Open `http://127.0.0.1:4431` and sign in as `community-admin@localhost.example`. The password is in `../linear-bits/.local/community/admin-password`.
2. Open `http://127.0.0.1:4431/erp/workspaces` and create a company workspace.
3. You should land on **Settings → Getting started**, which lists the first steps for the new company.

To check the code without running the platform, prepare the native library and run the architecture and Go checks. These need only `linear-bits` and `linear-erp`:

```bash
make backend-native
make arch
make backend-test
```

[Development](docs/DEVELOPMENT.md) covers your own database, the web tests, PostgreSQL tests and linking the ERP into another backend.

## How it works

The host compiles the ERP's Go module into its API and bundles the React modules into its web app. Both run on one origin, with one session and one database.

```mermaid
flowchart LR
  browser["Browser<br>shell and modules"] -->|"/api/v1"| api["LinearBits API"]
  api --> contract["erpcontract<br>Runtime"]
  contract --> runtime["ERP runtime<br>session, tenant, role"]
  runtime --> modules["56 backend modules<br>in 8 suites"]
  modules --> db[("PostgreSQL<br>row-level security")]
  addons["Add-ons"] -->|"generated data"| modules
  ml["ML service<br>separate process"] --> db
```

The ERP registers itself with the host through a small Go contract, and only when the host is built with the `erp_embedded` tag. A signed-in request to a workspace is matched to a company and a role before it reaches a module.

Modules never import one another. They cooperate through declared capabilities, which is why a workspace can turn an optional one off without breaking the rest. [Architecture](docs/ARCHITECTURE.md) explains the contract, suites, tenancy and the checks that keep these boundaries.

## Modules

The web app has 45 modules in 8 suites: 7 business suites and the platform kernel, which is always present. Behind them are 56 backend modules. The [backend guide](backend/README.md#modules) lists those.

A module appears for a member when the build includes its suite, the workspace has it turned on and the member's role allows it.

<details>
<summary><strong>Commerce</strong> (9 modules)</summary>

| Module | What it covers |
| --- | --- |
| [B2B](web/modules/sales/b2b) | Trade customers on contract terms, priced by their B2B tier. |
| [Catalog](web/modules/operations/catalog) | Products and their variants, with the categories, brands, units, and attributes that describe them. |
| [Gift cards](web/modules/customers/giftcards) | Gift cards sold or given, their balances, top ups, and every redemption. |
| [Loyalty](web/modules/customers/loyalty) | Points programs, each customer's balance, and every point earned or spent. |
| [Point of sale](web/modules/sales/pos) | The till with its offline sales queue, open cashier sessions, the end of day, registers, and paired terminals. |
| [PriceTag Studio](web/modules/sales/price-tags) | Design price tags, shelf labels, promo signs and retail ads, bind them to products, and print or export them. |
| [Promotions](web/modules/sales/promotions) | Automatic discounts at checkout: percentage, amount off, buy X get Y, and spend tiers. |
| [Returns](web/modules/sales/returns) | Refunds given at the till and return authorizations waiting for review. |
| [Sales](web/modules/sales/sales) | Quotations, sales orders, and invoices, with the price lists, coupons, and customer groups behind them. |

</details>

<details>
<summary><strong>Supply chain</strong> (2 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Inventory](web/modules/operations/inventory) | Warehouses, what is on hand in each, every movement of stock in and out, and making items from their parts. |
| [Purchasing](web/modules/finance/purchasing) | Suppliers and their contracts, purchase orders, and requests for quotation. |

</details>

<details>
<summary><strong>Finance</strong> (4 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Budgeting](web/modules/finance/budgeting) | Yearly budgets and their lines by account, how each line compares with the ledger, plus demand forecasts from stock movements and the replenishment plan they drive. |
| [Finance](web/modules/finance/finance) | The books: cash, receivables and payables, the financial statements, bank reconciliation, tax filing, journals and ledger, payments, bills, and expenses. |
| [Fixed assets](web/modules/finance/assets) | The asset register, asset categories, depreciation schedules, and the depreciation they posted. |
| [Tax](web/modules/finance/tax) | Tax rates and the zones they apply in. |

</details>

<details>
<summary><strong>People</strong> (10 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Benefits](web/modules/people/benefits) | Benefit plans and the employees enrolled in them. |
| [Commissions](web/modules/sales/commissions) | What each salesperson earns on till sales and invoices, from approval to payout on its own or with payroll. |
| [HR](web/modules/people/hr) | Employees, departments, leave, attendance, and public holidays. |
| [Payroll](web/modules/people/payroll) | Pay runs, payslips, one-off pay items, sales commission, salary components, and income-tax bands. |
| [Performance](web/modules/people/performance) | Employee goals and periodic performance reviews. |
| [Recruitment](web/modules/people/recruitment) | Open roles, the hiring pipeline, interviews, and every candidate. |
| [Staff scheduling](web/modules/people/scheduling) | Staff rotas and the shifts employees work. |
| [Timesheets](web/modules/people/timesheets) | Hours worked per pay period, submitted and approved for payroll. |
| [Tips](web/modules/sales/tips) | Tips taken at checkout, owed to each cashier until paid out. |
| [Training](web/modules/people/training) | Courses and the employees assigned to them. |

</details>

<details>
<summary><strong>CRM and service</strong> (9 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Bookings](web/modules/customers/bookings) | Appointments with customers, the services they book, the calendar of the day, and the fee or refund when one is cancelled. |
| [Collaboration](web/modules/workspace/collaboration) | Tasks and projects the team works through, and the notifications sent to you. |
| [Customers](web/modules/customers/customers) | Customer contacts, account balances, and credit terms. |
| [Events](web/modules/operations/events) | Events and their sessions, the tickets on sale for each, and the box office at the door. |
| [Knowledge](web/modules/workspace/knowledge) | The team's knowledge base: articles written, reviewed, and published for everyone. |
| [Memberships](web/modules/customers/memberships) | Customers enrolled in a membership tier, and the tiers with their discounts and prices. Selling or renewing a membership raises its invoice. |
| [Reservations](web/modules/customers/reservations) | Table bookings, the floor they fill, the areas and tables the floor has, and the deposits held for large parties. |
| [Subscriptions](web/modules/sales/subscriptions) | Recurring billing: what each customer subscribes to, what it costs, and when it bills next. |
| [Support](web/modules/operations/support) | Help-desk tickets and customer cases, worked to resolution, with the articles that answer common questions. |

</details>

<details>
<summary><strong>Analytics</strong> (4 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Assistant](web/modules/overview/assistant) | Ask about sales, cash, customers, stock and the ledger in plain words; answers come from your reports and say which ones. |
| [Dashboard](web/modules/overview/dashboard) | Takings, best sellers, payment methods and stock to reorder, plus advisors that flag what needs a look today. |
| [Operations](web/modules/operations/operations) | Approval requests, CSV/JSON import wizard, import history, and bulk data exports. |
| [Reports](web/modules/overview/reports) | Headline reports, sales and ledger transactions over any range of company days, a pivot builder, and the audit trail of who changed what. |

</details>

<details>
<summary><strong>Automation</strong> (4 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Developer tools](web/modules/automation/dev-tools) | Cron expression builder, epoch/timestamp converter, and UUID/GUID forge. |
| [Edge functions](web/modules/automation/edge-functions) | Custom serverless handlers and live test invocation inside the ERP runtime. |
| [Templates](web/modules/workspace/templates) | The layouts invoices, quotations, sales orders and purchase orders print with. |
| [Workflows](web/modules/automation/workflow) | Automations that run on ERP events, schedules, and webhooks. |

</details>

<details>
<summary><strong>Platform kernel</strong> (3 modules)</summary>

| Module | What it covers |
| --- | --- |
| [Docs library](web/modules/workspace/docs) | Linear ERP documentation: its architecture and every backend module. |
| [People and access](web/modules/workspace/access) | Who can open this workspace and with which roles, its companies, usage, billing, and security. |
| [Settings](web/modules/workspace/settings) | How the business is set up: apps, company, finance, stock, till and module rules. |

</details>

## Commands

Run these from the repository root.

| Command | What it does |
| --- | --- |
| `make help` | Lists the targets |
| `make backend-native` | Prepares the native rules library that Go links. Run it once, and again after cleaning `backend/bin/` |
| `make backend-vet` | Runs `go vet` |
| `make backend-test` | Runs the short Go tests, no database |
| `make arch` | Checks backend, web and ML architecture rules |
| `make menu` | Regenerates the sidebar and launcher data from the module manifests |
| `make generated` | Checks that generated files match their sources |
| `make check` | Runs vet, architecture checks, short Go tests and the generated-file check |

`make menu`, `make generated` and `make check` also need the host's npm packages: run `make -C ../linear-bits install` first. `make -C ../linear-bits community-dev` installs them too.

Web tests run from the host. They also need [Memory Language](https://github.com/LinearBits/linear-memory-language) cloned as `../linear-memory-language`.

```bash
npm --prefix ../linear-bits/web run typecheck
npm --prefix ../linear-bits/web run test:erp
```

## Configuration

These are the settings you are most likely to need. [Configuration](docs/CONFIGURATION.md) has the rest.

| Setting | Default | Effect |
| --- | --- | --- |
| `ERP_ENABLED` | `auto` | Starts the ERP when the database holds its tables. `true` makes a failure fatal, `false` turns it off. |
| `APP_ENCRYPTION_KEY` | none, required | Encrypts stored secrets. Generate it with `openssl rand -hex 32`. |
| `VITE_ERP_SUITES` | all | Suites in the web build, for example `commerce,supply`. |
| `ERP_SUITE_SCHEMAS` | every suite | Which suites keep their tables in their own PostgreSQL schema. |
| `TENANT_TOGGLEABLE_PLUGINS` | empty | Optional modules a workspace administrator may turn on. |

## Repository layout

| Path | Contents |
| --- | --- |
| [`backend/`](backend/README.md) | The Go module `github.com/LinearBits/linear-erp`: runtime, 56 modules, commands and quality checks |
| [`web/apps/erp/`](web/apps/erp/README.md) | ERP shell, routing, page kit and shared components (`@erp`) |
| [`web/erpPlatform/`](web/README.md#platform-console) | Operator console at `/admin/erp`, plus the ERP API client and session store (`@erp-platform`) |
| [`web/modules/`](web/README.md#modules) | The 45 modules, one folder each, as `<domain>/<id>` |
| [`packages/erp-shared/`](packages/erp-shared/README.md) | Generated permission aliases and route paths |
| [`addons/`](addons/README.md) | Data add-ons: industry packs, label templates and the Egypt locale |
| [`ml/`](ml/README.md) | Machine learning workspace: the ERP service and the labeling runtime |
| [`scripts/`](scripts/README.md) | Web architecture check and generators |
| [`docs/`](docs/README.md) | Guides and images |

Database migrations live in the host, in `linear-bits/backend/db/migrations`.

## Documentation

| Guide | Read it to |
| --- | --- |
| [Architecture](docs/ARCHITECTURE.md) | Understand the runtime contract, suites, tenancy, web layers and checks |
| [Development](docs/DEVELOPMENT.md) | Set up a workspace, run tests, add a module or link the ERP into a backend |
| [Configuration](docs/CONFIGURATION.md) | Look up a setting or a startup error |
| [Backend](backend/README.md) | Find your way around the Go module |
| [Web](web/README.md) and [ERP app](web/apps/erp/README.md) | Build screens with the shared kit |
| [Add-ons](addons/README.md) | Change packs, labels or locale data |
| [ML workspace](ml/README.md) and [ML service](ml/services/erp/README.md) | Train and serve predictions |
| [Documentation index](docs/README.md) | See every document in this repository |

## Release and deployment

The web app and API ship with the LinearBits host. To identify the live ERP version, look up `linear-erp` in `.github/workspace-revisions.json` at the deployed host commit. See the [host deployment guide](https://github.com/LinearBits/linear-bits/blob/main/docs/DEPLOYMENT.md). Check the license map at the exact revision you use.

The [ERP ML service](ml/services/erp/README.md) and [Label Studio backend](ml/tooling/labeling/README.md) have [separate image builds](ml/README.md#images). Publishing the source tag does not deploy either service.

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `Only one of ../linear-erp and ../linear-job is checked out` | The host builds the two suites together | Clone `linear-job` beside this repository |
| `linear-erp web arch check needs linear-bits checked out beside linear-erp` | The host is missing or renamed | Clone it as `../linear-bits` |
| Go cannot find `./bin/zen-go` | The native library is not prepared | Run `make backend-native` |
| `make generated` reports a difference | A source changed without its generator | Run the generator named in [Generated files](docs/DEVELOPMENT.md#generated-files) |
| The API answers `erp_not_mounted` | The host started without the ERP | Check the build tag, `ERP_ENABLED` and the startup log |
| A module is missing from the sidebar | Its suite is not in the web build, or the module is off for the workspace | Check `VITE_ERP_SUITES`, then **Settings → Apps** |

More are in [Development](docs/DEVELOPMENT.md#troubleshooting) and [Configuration](docs/CONFIGURATION.md#error-messages).

## First contribution

Trace the **café starter pack** from the [pack guide](addons/industry-packs/README.md) to [its definition](addons/industry-packs/src/packs.ts). Check that the listed modules and receipt match. If they differ, include the pack ID and expected behavior in the [add-on data report](https://github.com/LinearBits/linear-erp/issues/new?template=addon_data_error.yml). After [setup](#quick-start), run the check for generated data:

```bash
make generated
```

## Contributing and support

- [Contributing](CONTRIBUTING.md) explains the checks, the contributor agreement and review.
- [Support](SUPPORT.md) says where to ask. You can also [open an issue](https://github.com/LinearBits/linear-erp/issues/new/choose).
- [Security](SECURITY.md) explains how to report a vulnerability privately.
- The [Code of Conduct](CODE_OF_CONDUCT.md) applies everywhere in the project.

## Licensing

The [Business Source License 1.1](LICENSE) (`BUSL-1.1`) covers the [designated application code](LICENSE-MAP.md#application-code). It permits copying, modification, redistribution and non-production use. The production grant covers personal, noncommercial study and closed, no-fee courses at nonprofit educational institutions for their students and teaching staff. For other production uses, including a competing hosted service, you need [separate permission](COMMERCIAL-LICENSE.md) unless you already hold the necessary rights.

Each covered version becomes available under [GNU AGPL version 3 only](LICENSE-AGPL) on December 15, 2030 or the fourth anniversary of its first public BSL distribution, whichever comes first. Until then the covered code is source available. [Canvas](LICENSE-CANVAS.md), separate packages, content, artwork, [marks](TRADEMARKS.md) and [third-party materials](ATTRIBUTIONS.md) have their own terms. [Earlier grants](LICENSE-MAP.md#earlier-grants) remain in effect.

See [NOTICE](NOTICE), the [contributor agreement](CLA.md) and the [source release checklist](RELEASE_CHECKLIST.md).

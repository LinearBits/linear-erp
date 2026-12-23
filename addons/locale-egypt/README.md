<div align="center">

# Egypt localization pack

**The bilingual Arabic/English chart of accounts, posting accounts, VAT zone and payroll income-tax brackets the LinearBits ERP gives every new Egyptian company, in EGP.**

[![License: AGPL-3.0-or-later](https://img.shields.io/badge/license-AGPL--3.0--or--later-2563eb)](LICENSE)
[![Version 1.0.3](https://img.shields.io/badge/version-1.0.3-0f766e)](package.json)
![69 accounts](https://img.shields.io/badge/accounts-69-0ea5e9)
![55 posting accounts](https://img.shields.io/badge/posting%20accounts-55-f59e0b)
![1 VAT rule](https://img.shields.io/badge/VAT%20rules-1-7c3aed)
![7 payroll brackets](https://img.shields.io/badge/payroll%20brackets-7-16a34a)

[What's inside](#whats-inside) · [How it reaches the ERP](#how-it-reaches-the-erp) · [Use it](#use-it) · [Run it locally](#run-it-locally) · [Needs review](#needs-review) · [Contributing](../../CONTRIBUTING.md)

</div>

## Why this pack

A shop in Egypt keeps its books in EGP, charges VAT, withholds income tax from salaries, and its accountant reads the chart of accounts in Arabic. The LinearBits ERP used to copy those settings into each Egyptian company's seed data, while a company created in the ERP got an English-only chart. This pack is the one place they live now:

- **One chart for every Egyptian company.** The ERP loads it when a company whose country is Egypt (or that names no country and keeps its books in EGP) is created, and when a manager loads the standard chart from Finance.
- **Posting works from the first sale.** Every posting symbol the ERP's posting engine books to maps to an account of the right type.
- **Reviewable.** Each value comes from the Egyptian companies' books or the ERP's country defaults, and what still needs an accountant's confirmation is listed under [Needs review](#needs-review).

## What's inside

| | |
| --- | --- |
| **69 accounts** | 17 asset, 20 liability, 4 equity, 6 revenue and 22 expense accounts, each with an English and an Arabic name, the ERP subtype that classifies it, and whether it is a system account (54 are). The chart is flat, as the Egyptian companies' books are: no account has a parent. |
| **55 posting accounts** | The account each ERP posting symbol (`cash`, `sales_tax_payable`, `payroll_expense`, …) books to. |
| **1 VAT zone** | The default zone `Egypt` (`EG`) with its standard VAT rule at 14%. |
| **7 payroll brackets** | The progressive income-tax bands payroll withholds, from 0% up to 40,000 EGP to 27.5% above 1,200,000 EGP of annual taxable income. |
| **Currency** | EGP. |

## How it reaches the ERP

The ERP reads this folder directly. `scripts/generators/build-erp-packs.mjs` writes the pack to `backend/internal/platform/localepack/egypt.json`, which is embedded in the ERP's Go build. The same data is packaged for npm as `@linearbits/locale-egypt`.

```mermaid
flowchart LR
  A["src/*.ts<br>accounts, posting accounts,<br>tax zones, payroll brackets"] --> B["build-erp-packs.mjs"]
  B --> C["embedded locale JSON<br>in the ERP"]
  C --> D["finance: chart and posting profile"]
  C --> E["tax: default zone and rules"]
  C --> F["payroll: income-tax brackets"]
```

The ERP names each account `Arabic - English` (for example `الخزينة - Cash on Hand`), the way the Egyptian companies' books already do. A company that already has an account with a pack code keeps it as it is. A company that chose a different sales tax rate at signup gets that rate instead of the pack's VAT rule, and one that charges no tax gets the zone without rules.

## Use it

```js
import { locale } from '@linearbits/locale-egypt';

const vatPayable = locale.accounts.find((account) => account.code === '2200');
// { code: '2200', nameEn: 'VAT Payable', nameAr: 'ضريبة القيمة المضافة المستحقة', type: 'liability', ... }
```

The same data is available as plain JSON at `@linearbits/locale-egypt/locale.json`. The TypeScript types (`Locale`, `Account`, `PostingAccount`, `TaxZone`, `TaxRule`, `PayrollBracket`) ship with the package.

## Run it locally

Use Node.js 24.19 or later and a sibling [LinearBits platform](https://github.com/LinearBits/linear-bits) checkout with its SDK built. Run these commands from the parent of both checkouts. The test script builds the npm package and preview first.

```bash
git clone https://github.com/LinearBits/linear-erp.git
cd linear-erp
npm install --prefix addons --no-save --package-lock=false --legacy-peer-deps typescript@5.9.3 qrcode@1.5.4 ../linear-bits/packages/sdk
npm --prefix addons/locale-egypt test
cd addons/locale-egypt
npm pack --dry-run
```

`npm test` builds `dist/` (the compiled module, its types and `dist/locale.json`) and runs the checks.

## Repository layout

| Path | What it holds |
| --- | --- |
| `src/accounts.ts` | The chart of accounts. |
| `src/posting.ts` | The account each posting symbol books to. |
| `src/tax.ts` | The tax zone and its rules. |
| `src/payroll.ts` | The payroll income-tax brackets. |
| `src/types.ts` | The types of the pack. |
| `src/index.ts` | The pack, as `locale`. |
| `scripts/build-locale.mjs` | Writes `dist/locale.json`. |
| `scripts/build-pages.mjs` | Builds the static catalog preview in `preview/index.html`. |
| `test/` | The pack's rules, and what they are checked against: the posting engine's requirements, and an Egyptian company's books from the ERP seed data (`test/fixtures/erp-seed-egypt.json`). |

## Quality checks

`npm test` fails when any of these break:

- Account codes are unique four-digit codes in ascending order, and every account has an English and an Arabic name and a known type.
- The chart has a system account of every subtype the ERP's posting engine needs, and every posting symbol maps exactly once to an account of the type it needs.
- There is one default tax zone, in Egypt, and its rules have unique codes and rates between 0 and 100%.
- Payroll brackets start at zero, each starts where the one below ends, and only the top band has no upper bound.
- `dist/locale.json` matches the books of the Egyptian company in the ERP seed data whose chart is bilingual, copied to `test/fixtures/erp-seed-egypt.json`: the same accounts in the same order with the same types, subtypes, system flags and parents, named as the books name them; the same posting accounts; the same default tax zone; and the same payroll table. The exceptions are the ones listed under [Needs review](#needs-review): account 2200's name, the Arabic names translated for this pack, and the VAT rule, which the books do not charge.

## Needs review

An accountant should confirm these before the pack is relied on for a company's statutory books:

- **Payroll brackets.** The bands are the table the Egyptian companies' payroll uses, in EGP of annual taxable income. Confirm they match the income tax law in force for the payroll year, and whether payroll must apply any exemption or rule that plain progressive bands do not express. In particular, the ERP's payroll engine applies the bands as plain marginal rates: if the law removes the lower bands for high annual incomes (a review of this pack raised this for incomes above about 600,000 EGP), withholding on those salaries comes out too low.
- **VAT.** The 14% standard rate comes from the ERP's country defaults for Egypt. The Egyptian companies' own default zone has no rules (they charge no VAT). Confirm for each company whether it is VAT-registered, and whether it sells anything taxed at another rate or exempt; the pack has one standard rule only.
- **Account 2200.** The Egyptian companies' books name it `ضريبة القيمة المضافة 14% - VAT Payable`. The pack leaves the rate out of the name, so the name stays right for any rate.
- **Translated Arabic names.** The Egyptian companies' books name these accounts in English only, so their Arabic names were translated for this pack: 1020, 1030, 1040, 1150, 1180, 1210, 1220, 1230, 1250, 1260, 1300, 2010, 2050, 2100, 2110, 2120, 2130, 2140, 2145, 2150, 2160, 2170, 2180, 2210, 2220, 2300, 2350, 2360, 2500, 3200, 3900, 4100, 4200, 4300, 4900, 4950, 5100, 5150, 5200, 6010, 6020, 6050, 6350, 6360, 6500, 6650, 6710, 6800, 6900 and 6950.
- **Shop wording.** Accounts 6100 (`إيجار المحل`, shop rent) and 6400 (`Store Supplies`) keep the retail names of the Egyptian companies' books; a company that is not a shop may rename them.
- **Not included.** Salary components (such as the employee social insurance deduction the Egyptian companies' payroll uses), fiscal year settings and whether prices include VAT are set per company in the ERP and are not part of this pack.

## Contributing

Read the [contribution guide](../../CONTRIBUTING.md) and use the [Add-on data error form](https://github.com/LinearBits/linear-erp/issues/new?template=addon_data_error.yml) to identify the affected account or rule. Include its effective date and a public source when available. Follow the [Code of Conduct](../../CODE_OF_CONDUCT.md) and [report security issues privately](../../SECURITY.md).

## License

The npm archive includes the TypeScript source and a standalone compiler configuration. To rebuild an extracted package with TypeScript 5.9.3 and the SDK installed, copy `dist/tsconfig.source.json` to `tsconfig.json` in the package root, then run `npm run build`. Keep `LICENSE.txt` and `NOTICE.txt` alongside the generated preview pages.

Copyright © 2026 Ahmed Abdelmaaboud / LinearBits. This add-on uses the [GNU Affero General Public License v3.0 or later](LICENSE). See [NOTICE](NOTICE) for attribution.
